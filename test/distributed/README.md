# Check distributed work

Use the public checkout root. These checks do not require a WorkTutor account
or a personal task list. Never point them at an operating database.

```sh
(cd cli && go test -race ./... && go vet ./...)
python3 test/distributed/run.py --seed 412
python3 test/distributed/run.py --seed 20261212 --actors 48 --steps 2000
```

The Python standard library runner builds a temporary CLI. Only the
`simulation` build accepts clock and crash controls. Separate processes
share a new SQLite store. The test checks expiry, renewal, session and
claim checks, loss of replies, process exits before and after commit,
external effects, stale submissions and recovery from damaged task fields.
An independent model checks the holder and expiry. A second pass recalculates
the hashes, walks claim intervals and compares acknowledged notes.

The runner saves a failed schedule as `failure-SEED.json` without claim
tokens. Use `python3 test/distributed/run.py --replay failure-SEED.json`.
This regenerates the command schedule. The operating system can select a
different winner in a real race. The test checks the same invariants.

Go test `TestTransport` uses seed 412 and two SQLite stores. It partitions
a loopback link, delays and drops replies, changes delivery order and repeats
events. It checks missing parents, damaged payloads, forged decisions and
convergence. Both sides run the production exchange code. `TestV3Migration`
checks earlier IDs, notes, links, the old claim and repeated open.
`TestDigestVector` shares a fixed UTF-8 example with the private site.

## Private site check

Use a trusted checkout with its own test PostgreSQL database and the
coordination migrations. Supply the path as the only argument.

```sh
sh test/distributed/site.sh "$SITE"
```

The test starts a temporary loopback endpoint. It uses two temporary homes
and test accounts. The site uses its test transaction and the Go worker.
It checks the transfer, cancellation fence, mirror, owner, concurrent claims,
order conflicts, offline branches, retries, recovery and matching histories.
The test command does not deploy a site or enable a personal connection.
The server requires an explicit `WT_ENGINE_BIN` built with `-tags coordination`.
This worker and the simulation controls are excluded from release builds.
