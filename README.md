# WorkTutor CLI

Use `wt` from any directory. The Go executable needs no Git repository, service,
or account for local work. Task management is optional. `wt goal` prints a
brief without opening the database or connecting to the website.

## Start

```sh
wt goal "Prepare an event"
a=$(wt add "Confirm the date" --project Events --silent)
b=$(wt add "Prepare invitations" --project Marketing -p 1 --silent)
wt dep add "$a" blocks "$b"
wt update "$b" -d "Use the approved guest list" --limits "Draft only" --check "Verify the date"
wt ready
wt blocked
wt close "$a"
wt next
wt ui
```

The example assumes an empty backlog. `wt ui` prints a loopback URL. Open it on
this computer. The view is read-only. Refresh to see changes. Select a row for
details. Stop the server with Ctrl+C. Use it on a trusted computer because
other local processes can read the view.

## Find and manage work

- `wt create` and `wt add` do the same thing. Only the title is necessary.
  Priority runs from 0 (first) to 4. The default is 2. Older tasks come first
  at the same priority.
- `wt list` shows all unfinished tasks. Use `--all` to include closed tasks.
  Use `--project Events`, `--search date`, `--status active`, or `--limit 20`
  to narrow the list. The project name is an exact match.
- `wt show ID` shows the work brief. `wt history ID` shows changes.
  `wt recap` shows recent changes across projects.
- `wt dep remove A blocks B` removes the dependency. Closing A also makes B
  available if B has no other open prerequisites. Cycles are refused.
- `wt review` lists returned results. Use `wt show ID` to check evidence.
  Use `wt close ID` to accept the result or finish direct work.
  Use `wt reopen ID` to return it for more work.
- Add `--json` to task commands for scripts. Errors go to stderr and return
  a nonzero exit code. An empty list is `[]`. A request for one task fails
  when none is available. Use `wt COMMAND --help` for options.

## Claim work

Use `wt next --claim` to select and reserve one ready task in one operation.
Use `wt start ID` to claim a specific task. A claim reserves work. It grants
no authority to act. Check the task limits and the owner's instructions.

The following example uses jq. Keep the claim token private.

```sh
result=$(wt next --claim --agent writer --ttl 30m --json) || exit 1
id=$(printf '%s' "$result" | jq -r .id)
export WT_CLAIM=$(printf '%s' "$result" | jq -r .claim)
wt show "$id"
wt renew "$id"
# After you check the result, supply the actual evidence.
wt submit "$id" --evidence "Checked the dates in the draft against the calendar"
unset WT_CLAIM result
```

Use `wt release ID` to return a claim without a result. A claim lasts 30
minutes by default. Set `--ttl` from 1 second to 24 hours in whole seconds.
Renew before expiry. If renewal fails, stop work and check the task.
Expiry makes work available again. It cannot undo external actions.
Set `WT_AGENT` for a consistent name in the history. Agent names are labels.

## Select storage

Local mode stores one SQLite database at `~/.worktutor/tasks.db`.
Set `WT_HOME` to a private absolute directory to use a different database.
Keep the file on one machine. To back it up, stop all writers and copy the
file or use SQLite's backup command. Protect backups like the original file.

For the optional REST pilot, use a server with the Tasks migration applied.
Ask the operator for a personal Tasks token. Put it in `WT_TOKEN` with a secret
manager. Set the origin of that server in `WT_URL`. For local development use
`http://127.0.0.1:4177`. Other hosts require HTTPS.

```sh
export WT_MODE=remote
wt ready
wt ui
# Stop the view before switching.
unset WT_MODE WT_URL WT_TOKEN
```

All agents for the same account can see and change its entire remote queue.
Only use trusted agents. Remote mode has no automatic fallback or sync.
If a write times out, inspect `wt recap` and the task before you retry.
Offset pages can shift while the queue changes. Use a claim for assignment.

## Build and check

Use Go 1.26 or later. Run from this directory.

```sh
go build -o wt .
go test -race ./...
go vet ./...
./smoke.sh wt
./workflow.sh
```

The smoke test checks two directories with a temporary home. The workflow
test uses Node.js to read JSON. Run these tests in local mode.

## Private npm package

Run `npm pack` on the target platform. It builds a native executable for that
operating system and CPU. The archive supplies both `wt` and `worktutor`.
The target machine needs Node.js and npm to use the wrapper. It does not
need Go. The archive is private and has no npm dependencies.

```sh
npm pack
npx --package="$PWD/worktutor-0.2.0.tgz" wt --help
npm install -g "$PWD/worktutor-0.2.0.tgz"
```

Use one installation method to avoid two copies of `wt` on your PATH.
