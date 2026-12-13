# WorkTutor

Use **Work** to get a result from your AI assistant. Use **Tutor** to
practise giving a clear request and checking the result. Both skills
work without a task list or account.

## Install once

The command for the npm release is `npx worktutor install`. This pilot
is private. Until publication, use the local package from a trusted build.
With Node.js and npm available, open a terminal in the folder with the archive.

```sh
npx --offline --package=./worktutor-0.9.0.tgz worktutor install
```

Start a new AI chat. Try **$work Draft a meeting invitation for Friday at
10. Leave the room blank. Do not send it.** You can also ask **$tutor Help
me check this invitation.** See [the first-use walkthrough](../test/ux/first-run.md).

The installer puts Work and Tutor in `~/.agents/skills`. It adds the
`worktutor` command and an optional `wt` alias in `~/.local/bin` on macOS and Linux or
`%APPDATA%\npm` on Windows. It reports a missing PATH entry and leaves
existing files and shell settings alone. If another program owns `wt`,
including Windows Terminal, use `worktutor`. The npm launcher registers
only the main name. The installer checks for conflicts before adding `wt`. If your AI app uses another
skills folder, use `worktutor install --dir PATH` to install only the skills there.
A check with `worktutor install --check` compares the installed files. If a copy
differs, review it before you change it. Keep one skill source per host.
[Standalone skills](https://github.com/worktutor/skills) remain available.

## Choose what to do

| I want to | Command |
| --- | --- |
| Practise without a connection | `worktutor tutor --offline` |
| See the free lessons | `worktutor tutor` |
| Read the first lesson | `worktutor tutor 1` |
| Keep an idea on this computer | `worktutor add "Check the room offers" --project Meetings` |
| Compare the plan with the return | `worktutor ui` |
| Connect a private online list | `worktutor login` |
| See only online tasks | `worktutor online list` |
| See only local tasks | `worktutor local list` |
| Check sync without a network request | `worktutor sync status` |
| Send all local tasks to My work | `worktutor sync on` |
| Stop sending changes | `worktutor sync off` |
| Disconnect the online list | `worktutor logout` |

The local list needs no Git, network or account. A new task does not give
an agent permission to act. You choose whether to accept the return.
The website features require a compatible server. Online work is separate.
Login leaves sync off. Use `worktutor online` to work directly in the online list. Never copy a token into your chat.

`worktutor tutor` reads the website's public lesson catalog. For diagnostics, use
`worktutor tutor 1 --verbose`. It prints the public tool names, endpoint and HTTP
status to standard error. It sends no chat, task, folder or account token.
Use the lesson link to save or remove completion on the website. The
installed Tutor skill also works offline.

## Optional agent instructions

Use `worktutor onboard` to preview the short instructions. Use `worktutor onboard --write`
to append them to the current AGENTS.md once. Installing skills does not
edit that file. Tracking needs an explicit request. `worktutor goal` can print
a brief without opening a database.

## Resume requested work

```sh
worktutor context --json
worktutor prime --project worktutor
worktutor prime --project worktutor --limit 2 --json
```

Check the folder, mode and permission to read the selected store first.
`worktutor prime` reads only the selected project. With no project, it gives
instructions and reads no tasks. In remote mode it uses the configured
server. It never switches stores. A project brief shows counts and a
sample of up to three orders per state by default. The limit is 1 to 10.

Use `worktutor prime ID` for one order and its recent history. It shows the claim
holder, expiry, latest note and recent decisions. It cannot restore a
private token. Use `worktutor show ID` to read all terms. Check ownership and
prior effects before resuming. If a result is in review, the acceptor
decides what happens next.

## Track a request

```sh
worktutor goal "Prepare an event"
id=$(worktutor add "Compare room offers" --project Events --silent)
worktutor list --project Events --status captured
worktutor prepare --template
worktutor ui
```

A title is enough to capture a request. Follow the
[Jidoka Work System Work Order guide](../WORK_ORDER.md) to prepare, claim,
check and return a result. Only a prepared order with no open dependency
can enter `worktutor ready`. The example needs no Git repository or account.

`worktutor ui` prints a loopback URL. Open it on
this computer. The view is read-only. Refresh to see changes. Select a row for
details. Stop the server with Ctrl+C. Use it on a trusted computer because
other local processes can read the view.

## Group related work and set the order

Use a **parent** to show what belongs together. Use a **dependency** to
show which result must be accepted first. A task has at most one parent
and can have many prerequisites. Both kinds of link reject cycles.

For example, plan a meeting. A person can draft the agenda while someone
else compares rooms. A location decision needs the comparison. The
invitation needs that decision.

Run this example in an unbound folder with local mode selected. It creates
six requests. The two headings can stay as titles. Prepare each assignment
when its terms are known.

```sh
plan=$(worktutor add "Plan the team meeting" --project events --silent)
room=$(worktutor add "Choose a room" --parent "$plan" --silent)
compare=$(worktutor add "Compare two room offers" --parent "$room" --silent)
decide=$(worktutor add "Confirm the room decision" --parent "$room" --silent)
agenda=$(worktutor add "Draft the agenda" --parent "$plan" --silent)
invite=$(worktutor add "Draft the invitation" --parent "$plan" --silent)
worktutor dep add "$compare" blocks "$decide"
worktutor dep add "$decide" blocks "$invite"
worktutor note "$compare" "Use the two offers from Lee. Confirm access before recommending a room."
worktutor tree "$plan"
worktutor tree "$invite" --deps
```

Use [the order example](../WORK_ORDER.md) to prepare the comparison.
Each order needs its own result, standard and evidence. Someone can accept
a comparison and still reserve the choice of room.

| Question | Command |
| --- | --- |
| What belongs to this project? | `worktutor tree --project events` |
| What are the immediate parts of the meeting plan? | `worktutor list --parent "$plan"` |
| What belongs under the room decision? | `worktutor tree "$room"` |
| What must happen before the invitation? | `worktutor tree "$invite" --deps` |
| What work can start anywhere under this plan? | `worktutor ready "$plan"` |
| What needs a result or a decision? | `worktutor blocked "$plan"` and `worktutor review "$plan"` |
| How can an agent claim one ready order under this plan? | `worktutor next "$plan" --claim --json` |
| What did the previous worker learn? | `worktutor show "$compare"` and `worktutor history "$compare"` |

The parent argument to a queue command selects all descendants and
excludes the parent. The store selects and claims one eligible order in
the same transaction. A prepared parent can be claimed separately. If it
needs a child's result, add an explicit dependency. Closing a parent
leaves its children unchanged. A request used as a prerequisite cannot be
dismissed. Remove the dependency if the required result changes.

Use `worktutor update ID --parent PARENT` to move a branch and `worktutor update ID
--parent none` to detach it. A new child inherits its parent's project in
an unbound folder. An explicit or bound project must match. Parent and
child stay in one project. Dependencies can cross project boundaries.

The Tree tab in `worktutor ui` keeps matching tasks under their ancestors. The
project tree hides finished branches. Use `worktutor tree --all` to include them.
A named tree includes its full branch. The JSON array uses `depth` for
indentation. A repeated prerequisite has `reference: true` on later paths.
Task JSON includes `children`, `blocks`, `depends` and `blocked_by`. Child
tasks also have `parent`. The latest note appears on the task. History
keeps all notes, authors, times and decisions. Notes cannot approve work
or change its terms.

## Projects and folder bindings

Run these commands from a folder that belongs to the project.

```sh
worktutor project create events --name "Event planning"
worktutor project link events
worktutor project list
worktutor project current
worktutor context --json
worktutor add "Confirm the date"
worktutor list --status captured
worktutor list --global
```

Use `worktutor project link events FOLDER` for each additional folder. Use
`worktutor project unlink FOLDER` to remove an exact binding. The folder defaults
to the current directory. A folder can have only one direct binding.
`worktutor project rename events conferences` keeps the UUID and existing tasks.
Supply `--name` to change the display name. Use a lower-case slug with
letters, digits, dots, underscores or hyphens.

Project selection follows this order.

1. An explicit `--project SLUG` or `--project UUID` wins. Use `--global`
   instead to ignore the folder and environment.
2. `WT_PROJECT` selects a registered slug or UUID. A bad override stops
   the command.
3. The closest bound folder wins, including the current folder.
   At the root of a linked Git worktree, an explicit binding wins over
   the main checkout. The main checkout wins over an outer folder.
4. With no match, lists cover all projects and new tasks have no project.
   `worktutor next --claim` requires a parent ID, a binding, a project override or `--global`.

Link the main checkout to cover its Git worktrees. Git must be available
for inheritance. Ordinary folder bindings work without Git. Separate
clones need separate bindings. A symlink and its target share a binding.
A binding changes the task queue only. Follow the instructions in the
checkout where you work.

`worktutor add`, `list`, `tree`, `ready`, `next`, `blocked` and `review` use this selection.
An ID addresses a specific task. `worktutor update ID` preserves its project
unless you specify `--project`. The visual backlog and recap cover all
projects. Use a slug in the visual project filter.

### Portable configuration

The CLI manages `~/.worktutor/projects.toml` beside the local database.
`WT_HOME` moves both. Set `WT_PROJECTS_FILE` to an absolute filename to
store only the bindings elsewhere. A symlink to an existing file in
your dotfiles repository also works.

```toml
version = 1

[[project]]
id = '7ac502a1-e666-4d90-8e75-db6914272b12'
slug = 'events'
name = 'Event planning'
folders = ['~/Documents/Events', '~/Source/calendar']
```

The CLI generates the UUID. Keep it unchanged across machines. Copy the
TOML file or a project entry, then adjust the folder paths. Use absolute
paths or `~/` paths. Missing folders on other machines are allowed.
The CLI validates the file and replaces it atomically on edits. It rewrites
formatting and comments. Review any private paths before sharing. Keep
the database, lock files and credentials out of dotfiles.

Registered projects use the UUID in the existing SQLite and REST project
field. The CLI shows the slug and adds `project_id` in JSON. Only the UUID
travels to the server for project selection. The server has no project
directory. Use the same TOML identities on every client. A second
`project create` generates a different UUID.

Unregistered task labels still work with `--project`. Creating a project
does not move old tasks. Use `worktutor project adopt events "Old label"` to move
all local tasks with that exact label, including closed tasks. For remote
records, use `worktutor update ID --project events` on the selected tasks.

### Optional Work skill

Ordinary `$work` requests do not use the CLI. To request tracking, say
`$work Track this in WorkTutor and prepare the invitation draft`. Use
`$work Show wt-0123456789` for a read, or `$work Claim the next task in
events` to request a claim. A claim needs authority. The skill can still
do independent work if the CLI is missing. It cannot claim or record
work without access to the specified queue.

`worktutor context --json` reads the local registry without opening SQLite or
contacting the server. It returns the project identity or null, the
resolution, the storage mode and the explicit tracking policy.

## Find and manage work

- `worktutor create` and `worktutor add` do the same thing. Only the title is necessary.
  Priority runs from 0 (first) to 4. The default is 2. Older tasks come first
  at the same priority.
- `worktutor list` shows unfinished tasks in the selected scope. Use `--all` to include closed tasks.
  Use `--project Events`, `--search date`, `--status active`, or `--limit 20`
  to narrow the list. The project name is an exact match.
- `worktutor show ID` shows the work brief. `worktutor history ID` shows changes.
  `worktutor recap` shows recent changes across projects.
- `worktutor dep remove A blocks B` removes the dependency. Closing A also makes B
  available if B is prepared and has no other open prerequisites. Cycles are refused.
- `worktutor review` lists returned results. Use `worktutor show ID` to check evidence.
  The named acceptor can use `worktutor close ID --reason TEXT` to accept the
  result or `worktutor reopen ID --reason TEXT` to request a correction. Closing
  a capture dismisses the request. A prepared order must go through review.
- Add `--json` to task commands for scripts. Errors go to stderr and return
  a nonzero exit code. An empty list is `[]`. A request for one task fails
  when none is available. Use `worktutor COMMAND --help` for options.

## Labels, due dates and deferral

- Use `worktutor add "Compare offers" --label venue --label events`. Use
  `worktutor list --label venue` or `worktutor ready --label venue` to filter. A label
  also limits `worktutor next --claim`. Use lower-case letters, digits, dots,
  underscores and hyphens. Start with a letter or digit. Use up to 48
  characters. On update, the supplied labels replace the previous set.
  Use `worktutor update ID --clear-labels` to remove them.
- Use `worktutor update ID --due YYYY-MM-DD` to record a deadline. The agreed
  Work Order target still applies. `worktutor list --overdue` finds unfinished
  tasks after the due date. Use `--due none` to clear a deadline.
- Use `worktutor defer ID YYYY-MM-DD` to keep an unclaimed task out of the ready
  queue until the start of that UTC date. `worktutor list --status deferred`
  shows those tasks. `worktutor undefer ID` removes the delay early. The order
  and dependencies still control readiness. All dates use UTC.

## Claim work

Use `worktutor next --claim` to select and reserve one ready task in one operation.
Use `worktutor start ID` to claim a specific task. A claim reserves work. It grants
no authority to act. Check the task limits and the owner's instructions.

The following example uses jq in a linked folder. Keep the claim token private.

```sh
export WT_AGENT=writer WT_SESSION=room-check-1
result=$(worktutor next --claim --ttl 30m --json) || exit 1
id=$(printf '%s' "$result" | jq -r .id)
export WT_CLAIM=$(printf '%s' "$result" | jq -r .claim)
worktutor show "$id"
worktutor renew "$id"
# After you check the result, supply the actual evidence.
worktutor submit "$id" --evidence "Checked the dates in the draft against the calendar"
unset WT_AGENT WT_SESSION WT_CLAIM result
```

Use `worktutor release ID` to return a claim without a result. A claim lasts 30
minutes by default. Set `--ttl` from 1 second to 24 hours in whole seconds.
Renew before expiry. If renewal fails, stop work and check the task.
Give each worker a separate `WT_SESSION`. Keep the same value for that claim.
If you omit it, use the same agent name on each command. Names identify
work in the log. A name does not prove who used the command.

Use `worktutor verify ID` before you continue work. Before an external action,
check the authority in the Work Order. Run `worktutor effects ID` if an action
could change something outside the task list. This prevents automatic reassignment
after expiry. The acceptor must check what happened before using
`worktutor clear-effects ID --reason "Checked the booking record"`.
A claim reserves work. Only the Work Order can give permission.

See [history, claim policies and site coordination](../docs/guides/coordination.md)
to set the claim time, recover a lost reply or connect another computer.

## Select storage

Local mode stores one SQLite database at `~/.worktutor/tasks.db`.
This build upgrades the local database to schema 5 on the first normal
task command. Back up the old database first. Earlier clients cannot read
schema 5. `worktutor prime` never creates or migrates a database. On an older
database, run `worktutor list` after the backup. For remote mode, apply the
task parent and planning migrations on the server first.
Set `WT_HOME` to a private absolute directory to use a different database.
Keep the file on one machine. To back it up, stop all writers and copy the
file or use SQLite's backup command. Protect backups like the original file.

Run `worktutor login` and open the address on the same computer. Sign in to
WorkTutor with Google or email and approve access to one private list.
The command saves a task credential in `~/.worktutor/connection.json`.
The command uses a private file. Protect the folder.
Never put it in a dotfiles repository. On Windows, keep the normal private
user profile permissions. The credential lasts 30 days. To reconnect,
run `worktutor logout` and then `worktutor login`. If the computer is lost, disconnect all
task commands from **My work**. This connection cannot save lesson progress.

You can override the website with `WT_URL` before login. Only loopback
addresses can use HTTP. Other origins require HTTPS. A saved credential
is bound to its original website. For existing automation, `WT_MODE=remote`
selects the server and `WT_URL` plus `WT_TOKEN` can supply a separate
credential. The `local` and `online` prefixes take priority over the mode.
Only trusted agents should use the account. A registered project sends
its UUID. Its local display name and paths stay local. You can name that
project on the website. An unregistered label is sent as entered.

Check an online task before retrying a write after a timeout. Use a claim for assignment. See the
[connection walkthrough](../test/ux/connection.md).

## Share claims for one project

Only use this with a site that has the coordination service. Read the
[steps for site coordination and handback](../docs/guides/coordination.md)
before you transfer history.

- Run `worktutor connect meetings` on the original computer.
- Use `worktutor sync` in the connected folder or `worktutor sync --project meetings`
  anywhere. This sends queued material and receives missing changes.
- Use `worktutor disconnect meetings` on the original computer to return claim
  authority to that computer. Sign out only after a successful handback.

`worktutor context` checks the folder and the global mirror setting without
opening the database. Use `worktutor policy meetings` for claim authority.

## Show local tasks on the website

The default is off. You can keep using `worktutor ui` offline. Run `worktutor sync status`
to check the setting and the number of changes waiting to be sent.

1. Use `worktutor login` and check the website and account.
2. Use `worktutor sync on` only if you want to share **all local projects** with
   that account. This includes finished tasks, instructions, labels,
   dependencies, assignees, the latest note and evidence. Text that you
   enter can include sensitive data. The command omits claim tokens, the
   event log, folder bindings and local names of registered projects.
3. Open **My work** on the website. It shows read-only copies. Use the
   original computer for changes and claims. The separate `worktutor online`
   queue contains tasks you manage on the website.
4. Use `worktutor sync off` to stop future uploads. Existing copies stay on the site.

The commands manage `~/.worktutor/config.toml` or `$WT_HOME/config.toml`.

```toml
sync = false
```

You can set `sync = true` by hand. Run `worktutor sync` to send pending changes.
A local edit also sends up to 25 changed tasks. This includes edits with
`worktutor local`. There is no background process. If a send fails, your edit
is saved. Use `worktutor sync` to retry. You can check `sync_enabled` in
`worktutor context --json`. Sync uses the saved login. Environment tokens cannot
redirect it. After a login change, check the account and run `worktutor sync on`
to approve the new connection. Lesson progress is separate.

## Build and check

The board uses the Tailwind CSS in `ui.css`. The Go binary includes the
CSS and HTML. It makes no request for web fonts or scripts. After changes
to `ui.html`, use the standalone Tailwind CLI v4.1.11 to rebuild the CSS.

```sh
tailwindcss -i ui.input.css -o ui.css --minify
```

Use Go 1.26 or later. Start in the repository root.

```sh
mkdir -p dist
cd cli
go build -o ../dist/worktutor .
go test -race ./...
go vet ./...
cd ..
sh test/smoke.sh dist/worktutor
sh test/workflow.sh
sh test/projects.sh
```

The smoke test checks two directories with a temporary home. The workflow
and project tests use Node.js to read JSON. Run these tests in local mode.
To test real worktrees, set `WT_TEST_PRIMARY` and `WT_TEST_LINKED` to an
existing checkout and its linked worktree before running the Go tests.

## Private npm package

Go builds six native executables with CGO disabled. Each contains the
canonical Work and Tutor skills. The wrapper selects the matching file for
macOS, Linux or Windows on ARM64 or x64. The archive contains all targets
so installation needs no binary downloads or postinstall hook. A plain
Go build omits the bundled skills. Run the package commands from the root.
The build reads `skills/work` and `skills/tutor` in this checkout. The manifest records the versions, file counts and digests.

```sh
npm pack
sh test/package-test.sh
npm run cold
sh test/ux/linux.sh
npm run kit
```

See [the test guide](../test/ux/checks.md) for isolated checks and the full
website test. Do not publish the private package as part of testing.
