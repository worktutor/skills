"""Use independent processes with a shared temporary home. Never log credentials."""
import argparse
import concurrent.futures
import hashlib
import json
import os
from pathlib import Path
import random
import sqlite3
import subprocess
import tempfile
import threading

root = Path(__file__).resolve().parents[2]
parser = argparse.ArgumentParser()
parser.add_argument("--seed", type=int, default=412)
parser.add_argument("--actors", type=int, default=8)
parser.add_argument("--steps", type=int, default=50)
parser.add_argument("--replay", type=Path)
args = parser.parse_args()
if args.replay:
    vars(args).update(json.loads(args.replay.read_text())["parameters"])
assert 2 <= args.actors <= 128 and args.steps >= 1
rng = random.Random(args.seed)
trace = []
now = 2_000_000_000
claims = []
ack = set()
env = {k: v for k, v in os.environ.items() if not k.startswith("WT_")}


def run(*cmd, actor=0, token="", op="", crash="", code=0):
    variables = dict(env, WT_HOME=str(home), WT_TEST_CLOCK=str(now),
                     WT_AGENT=f"worker-{actor}", WT_SESSION=str(actor),
                     WT_CLAIM=token, WT_OP=op, WT_TEST_CRASH=crash, WT_MODE="local")
    p = subprocess.run([binary, *cmd, "--json"], cwd=home, env=variables,
                       capture_output=True, text=True, timeout=30)
    trace.append(dict(at=now, actor=actor, command=list(cmd), op=op, crash=crash,
                      exit=p.returncode))
    assert p.returncode in (0, 1, 93) and (code is None or code == p.returncode), (
        cmd[0], p.returncode, "expected", code)
    if p.returncode == 0:
        return json.loads(p.stdout)
    if p.returncode == 1:
        assert "locked" not in p.stderr and "constraint failed" not in p.stderr
    return None


def race(jobs):
    barrier = threading.Barrier(len(jobs))

    def worker(job):
        barrier.wait(timeout=20)
        return job()

    with concurrent.futures.ThreadPoolExecutor(len(jobs)) as pool:
        return list(pool.map(worker, jobs))


def check_history():
    # Independent verifier. Do not use the Go projection or its digest.
    seen, ops, tips, notes = set(), set(), set(), set()
    active_until, number, late = 0, 0, 0
    events = run("changes", "demo")
    for event in events:
        parents = event["parents"]
        assert sorted(set(parents)) == parents and seen.issuperset(parents)
        fields = ["worktutor.history"] + [event[k] for k in (
            "version", "project", "task", "op", "device", "session", "actor",
            "action", "at", "generation")]
        parts = [str(s).encode() for s in [*fields, len(parents), *parents, event["payload"]]]
        digest = hashlib.sha256(b"".join(str(len(s)).encode()+b":"+s for s in parts)).hexdigest()
        assert digest == event["hash"] and digest not in seen and event["op"] not in ops
        tips.difference_update(parents)
        seen.add(digest)
        ops.add(event["op"])
        tips.add(digest)
        at, action = event["at"], event["action"]
        body = json.loads(event["payload"])
        state = body.get("state", {})
        if action in ("claim", "claim-next"):
            assert at >= active_until and state["claim_number"] == number + 1
            number += 1
            active_until = state["expires"]
        elif action in ("renew", "release", "submit", "effects"):
            assert at < active_until
            active_until = state.get("expires", 0)
        elif action == "note":
            notes.add(body["note"])
        elif action == "late":
            assert not state
            late += 1
    assert ack == notes and late >= 1
    assert len(tips) == 1 and run("audit", "demo")["heads"] == sorted(tips)
    assert not any(t in str(events) for t in claims)
    return len(events), number, late


def exercise():
    global now
    (home / "policy.toml").write_text(
        '[default]\nseconds=12\nmaximum=30\n[project.demo]\nseconds=5\nacceptor="worker-0"\n')
    assert run("policy", "demo")["policy"]["seconds"] == 5
    key = run("add", "Compare offers", "--project", "demo", op="add")["id"]
    assert key == run("add", "Compare offers", "--project", "demo", op="add")["id"]
    run("add", "Wrong retry", "--project", "demo", op="add", code=1)
    run("prepare", key, "--file", str(root / "examples/venue.json"))
    for point in ("projection", "event", "commit"):
        run("start", key, op=point, crash=point, code=93)
        assert run("show", key)["status"] == ("active" if point == "commit" else "open")
        grant = run("start", key, op=point)
        assert grant["claim"] == run("start", key, op=point)["claim"]
        claims.append(grant["claim"])
        run("release", key, token=grant["claim"])
        run("start", key, op=point, code=1)
    contenders = list(range(args.actors))
    rng.shuffle(contenders)
    outcome = race([lambda a=a: run("next", "--claim", "--project", "demo", actor=a, code=None)
                    for a in contenders])
    assert sum(bool(x) for x in outcome) == 1
    grant = next(x for x in outcome if x)
    owner = contenders[outcome.index(grant)]
    token = grant["claim"]
    claims.append(token)
    assert grant["expires"] == now + 5
    run("verify", key, token=token, actor=(owner+1) % args.actors, code=1)
    run("renew", key, "--ttl", "31s", actor=owner, token=token, code=1)
    now += 4
    win, lose = race([lambda: run("renew", key, actor=owner, token=token),
                      lambda: run("start", key, actor=1, code=1)])
    assert win["expires"] == now + 5 and not lose
    now += 5
    win, lose = race([lambda: run("start", key, actor=1),
                      lambda: run("renew", key, actor=owner, token=token, code=1)])
    assert win and not lose
    run("release", key, token=token, actor=owner, code=1)
    for _ in range(2):
        run("submit", key, "--evidence", "Late", op="late", actor=owner, token=token, code=1)
    assert run("show", key)["status"] == "active"
    claims.append(win["claim"])
    run("effects", key, actor=1, token=win["claim"])
    run("release", key, actor=1, token=win["claim"], code=1)
    now += 6
    run("start", key, code=1)
    run("clear-effects", key, "--reason", "Checked", actor=1, code=1)
    run("clear-effects", key, "--reason", "Checked")
    # The model knows only the holder, expiry and tokens returned by the CLI.
    holder, expiry, secret = None, 0, ""
    for i in range(args.steps):
        now += rng.randrange(4)
        if now >= expiry:
            holder = None
        actor = rng.choice(contenders)
        action = rng.choice(["claim", "start", "renew", "note", "release", "verify"])
        if action == "note":
            note = f"note-{i}"
            run("note", key, note, actor=actor, op=note)
            ack.add(note)
        elif action in ("claim", "start") or not secret:
            cmd = ["start", key] if action == "start" else ["next", "--project", "demo", "--claim"]
            result = run(*cmd, actor=actor, code=0 if holder is None else 1)
            if result:
                holder, expiry, secret = actor, now + 5, result["claim"]
                claims.append(secret)
                assert result["expires"] == expiry
        else:
            if rng.random() < .65 and holder is not None:
                actor = holder
            result = run(action, key, actor=actor, token=secret, code=0 if actor == holder else 1)
            if result and action == "renew":
                expiry = now + 5
            elif result and action == "release":
                holder = None
    now += 6
    final = run("start", key)
    run("submit", key, "--evidence", "Report", token=final["claim"])
    run("close", key, actor=1, code=1)
    run("close", key)
    before = run("show", key)
    head = run("audit", "demo")["heads"][0]
    with sqlite3.connect(home / "tasks.db") as db:
        db.execute("UPDATE tasks SET title='damaged'")
    run("audit", "demo", code=1)
    run("rebuild", "demo", "--head", "0"*64, code=1)
    run("rebuild", "demo", "--head", head)
    assert run("show", key) == before
    return check_history()


with tempfile.TemporaryDirectory(prefix="worktutor-test-") as temp:
    home = Path(temp)
    binary = home / ("sim.exe" if os.name == "nt" else "sim")
    subprocess.run(["go", "build", "-tags", "simulation", "-o", binary, "."],
                   cwd=root / "cli", check=True, env=env)
    parameters = {k: vars(args)[k] for k in ("seed", "actors", "steps")}
    try:
        events, grants, late_count = exercise()
        print(json.dumps(dict(**parameters, processes=len(trace), events=events,
                              grants=grants, late=late_count)))
    except Exception:
        name = Path(f"failure-{args.seed}.json")
        name.write_text(json.dumps(dict(parameters=parameters, commands=trace), indent=2))
        print("Replay with python3 test/distributed/run.py --replay", name)
        raise
