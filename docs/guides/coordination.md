# Share work between agents

Work and Tutor work without tracking, an account, a server or an installed
command. The following steps apply only if you choose to track work.

## On one computer

Use one private `WT_HOME` on a local disk. Each agent uses the same SQLite
database. Give each worker a different `WT_SESSION`. Use `WT_AGENT` for a
short name. Keep the claim token in the worker's environment. Never put it
in a task, command argument, log or chat.

```sh
export WT_AGENT=writer WT_SESSION=room-check-1
worktutor policy meetings
worktutor next --project meetings --claim --json
```

Supply the returned claim as `WT_CLAIM` for that worker only. Check the
order and the permission to act. Use `verify ID` before work. Use `renew ID`
as a heartbeat before expiry. A renewal sets a new expiry from the current
authority time. Stop if verification or renewal fails. Use `release ID` to
return unused work or `submit ID --evidence TEXT` to request review.
The acceptor checks the return before `close ID`.

Set `WT_OP` to one new random value per write if you need safe retries.
Reuse the value only for an identical retry from the same session and
computer. Unset it before the next operation. A retry returns current task
data. It cannot revive an old claim. If you lost a reply without a retry key,
check the history before repeating the action.

## Optional policy file

Create `policy.toml` inside `WT_HOME`. The first section shows the defaults.
The example uses a shorter time for the meetings project. Use the project ID
in place of `meetings` for a registered project.

```toml
[default]
authority = "local"
seconds = 1800
maximum = 86400
renewal = "allow"
takeover = "safe"
late = "keep"
conflict = "review"
acceptor = ""

[project.meetings]
seconds = 600
maximum = 1200
acceptor = "Lee"
```

- `authority = "site"` blocks local changes until an explicit transfer.
  Changing the file cannot move authority back to the computer.
- `renewal = "deny"` prevents extensions. A claim expires at the specified
  second. The authority clock must be reliable.
- `takeover = "review"` requires a check after every expired claim.
  The default permits takeover only if no external effects were reported.
  Use `effects ID` before an authorized external action. Check the external
  system after interruption. Use `clear-effects ID --reason TEXT` only after
  expiry and a decision by the acceptor. No database can undo external actions.
- `late = "keep"` keeps late evidence from a known session in history for
  review. The submission fails and does not change the task. Use `"reject"`
  to discard it. Use `history ID` to read saved material.
- The only conflict rule in this pilot is `review`. Review stale drafts and
  evidence in history. Apply approved terms with `prepare` or `update`.
  Remove a dependency before adding one that would create a cycle.
- `acceptor` restricts close, reopen and clearance to the configured label.
  An empty label leaves the decision to the owner. This is a workflow check.
  People with full access to the store or account can use any label.
  Give access only to trusted agents. One account has one owner.

## Connect a project in the site pilot

The existing `sync on` option sends read-only copies. The following commands
transfer the power to grant claims. They require a site with the coordination
service enabled. The public site has no requirement to provide this pilot.

1. Review `worktutor changes meetings` in private. The transfer includes the
   full work history, including old notes and evidence. The client blocks
   common credential and machine path patterns. It cannot detect all private
   text. Keep a project local if it contains sensitive material.
   During import, WorkTutor replaces the paths of its local executable and
   versioned backup with labels before it hashes the event. The original
   text stays in the local SQLite records.
2. Release current claims. Check expired claims and any possible external
   effects. Remove links to other projects. Sign in with `worktutor login`.
3. Run `worktutor connect meetings`. The computer freezes local changes before
   the first transfer. Use `worktutor policy meetings` to check the authority.
   The site keeps the policy in effect at transfer.
4. If the reply is lost, repeat `connect meetings`. If you want to stop
   before acceptance, run `worktutor cancel-connect meetings`. The site must
   confirm cancellation and block delayed requests before local writes resume.
   Use `disconnect` below for an accepted transfer.
5. On another computer, sign in to the same account. Use
   `worktutor join meetings` in an empty project. For a registered project,
   use its same UUID on both computers. Do not copy the database.
6. Run `worktutor sync` in the connected folder. From another folder, use
   `worktutor sync --project meetings`. Both send queued material and receive
   missing changes. To check the last confirmed change, queued changes and
   claim authority offline, use `worktutor sync status --project meetings`.
   You can omit `--project meetings` in the project folder.
   The older `worktutor reconcile meetings` command also works. The website shows the results in My work. Use regular
   project commands for claims. The separate `online` list and the read-only
   mirror cannot grant a claim for these copies.

The site must be reachable for a claim, check, renewal, order edit, release,
submission or decision. Local lists are snapshots. Global claims skip
transferred projects. Select the project when you claim on the site.

For a connected project, `add TITLE --project meetings`, `note ID TEXT`,
`draft ID TEXT` and `evidence ID TEXT` queue material locally even when online.
Use only the title for a new task. You can read queued material with
`changes meetings`. Sync to see a capture on the
board. The site uses notes only for the current order revision. Drafts and
evidence stay in history for review. They cannot close or submit an order.

## Move from the local site to a hosted site

First test the new service with a disposable project. Confirm the destination
account and site address. Review the history in private. Only transfer it
when you have permission to share all its contents with that site.

1. Stop the workers. Run `worktutor sync --project meetings` on **each**
   computer. Check that the pending count in `worktutor audit meetings` is zero.
   Release current claims. Check any expired work and external effects.
2. Sync the original computer last. Record the head from `worktutor audit meetings`.
   Back up the database and the site. Run `worktutor disconnect meetings`
   on that computer. The site records the handback and stops granting claims
   before the original store can resume. If the reply is lost, repeat
   `disconnect meetings`. Never use a backup to take control by force.
3. Check `worktutor policy meetings` for local authority. The old site keeps
   an archived copy. Stop using its replicas. Keep the old login until all
   projects that use it have completed the handback.
4. Log out. Use `WT_URL=https://worktutor.ai worktutor login` only after the
   hosted service is ready. Run `worktutor connect meetings`. Check the original
   history, the handback and the new transfer with `worktutor changes meetings`.
   Use a fresh store for each additional computer. Join the same project ID.
   Do not copy credentials or the old database.

A handback can succeed only on the original computer. An unavailable site
cannot authorize it. A retired project cannot reconnect to the same site
account. Use a separate destination. A handback leaves the old snapshot on
the previous account. It does not delete that data.

## Check and recover the history

Run `worktutor audit meetings`. Save the reported head in another trusted
place. Use `audit meetings --head HASH` to compare the same version later.
The check verifies event hashes, parents, heads and task fields. Use
`rebuild meetings --head HASH` to restore task fields and links from intact
history. Keep a backup. Rebuild cannot recover missing history. Use `-`
as the project name for unassigned local work.

The history is a Merkle directed acyclic graph. Parent hashes connect changes.
They have no effect on the task tree or prerequisites. The digest is SHA-256
over length-prefixed UTF-8 fields. Each field starts with its decimal byte
count and a colon. Hash the following fields in order.

```text
worktutor.history, version, project, task, op, device, session, actor,
action, at, generation, parent count, each sorted parent hash, payload
```

Use decimal integers, lowercase hex digests and the exact JSON payload string.
Do not parse and serialize that string for verification. An operation ID is
unique. Identical deliveries have one effect. Concurrent offline material
can create branches. Only the authority can add the decision that joins them.

A hash checks integrity relative to a trusted head. It cannot prove identity
or permission. One local store or one authenticated site account serializes
decisions. Separate database copies can issue conflicting claims. Never run
a backup as a second authority. Odd authority generations belong to a local store. Even generations belong to a site. Each new claim increases the claim number for the task. The
authority checks the token, session, order revision, generation, number and
expiry together.

A connected command sends one cursor and the last confirmed head.
The first connection and a changed login also require an account check.
The site indexes the latest state of each task. An unchanged sync needs
no worker. Decisions load current tasks and the relevant claim records.
The first transfer and a new join still send the whole history.
Large projects can exceed request limits. Test with small projects before a wider rollout.
