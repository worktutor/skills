# Jidoka Work System Work Order

Use one order for one result that a named person can accept. Capture an
idea with a title. Prepare it when the assigner and assignee agree on
the result and the limits. The assignee chooses how to do the work within
that grant. A complete form alone gives no authority.

## Try a room comparison

Lee needs a comparison for a meeting of 20 people. Sam can use 15 minutes
to compare two offers. Lee keeps the decision to book. This example uses
the [two offers and the order](examples/venue.json). It needs a local
`worktutor` and `jq`. Run this example in a shell. Start in the CLI source
directory. The subshell uses a temporary home outside the checkout.

```sh
(
set -eu
umask 077
order="$PWD/examples/venue.json"
demo=$(mktemp -d)
trap 'rm -rf "$demo"' EXIT
export WT_HOME="$demo" WT_MODE=local
unset WT_PROJECT WT_PROJECTS_FILE WT_CLAIM
cd "$demo"
id=$(worktutor add "Compare two room offers" --project events --agent Lee --silent)
worktutor list --project events --status captured
worktutor prepare "$id" --file "$order" --agent Lee
worktutor ready --project events
worktutor show "$id"

# Sam checks the terms, claims the order and keeps the token private.
# The first return omits the fit calculations.
token=$(worktutor start "$id" --agent Sam --json | jq -er .claim)
WT_CLAIM="$token" worktutor submit "$id" --agent Sam \
  --evidence "Offer A has 24 seats for USD 80. Offer B has 16 for USD 60."
unset token
worktutor review --project events
worktutor show "$id"

# Lee requests a correction. Sam uses the same ID.
worktutor reopen "$id" --agent Lee --reason "Show spare or missing seats for 20."
token=$(worktutor start "$id" --agent Sam --json | jq -er .claim)
WT_CLAIM="$token" worktutor submit "$id" --agent Sam \
  --evidence "A | USD 80 | 24 - 20 = 4 spare
B | USD 60 | 16 - 20 = 4 short"
unset token
worktutor show "$id"
# Lee checks the two rows against the offers before acceptance.
worktutor close "$id" --agent Lee --reason "Both offers and fit calculations checked."
worktutor history "$id"
)
```

The decision covers the comparison only. Neither participant has booked
a room. In real work, wait for the named acceptor. Agent names are labels.
The pilot does not authenticate individual roles.

## Prepare your own order

Use `worktutor prepare --template` to print the JSON keys. Fill each value with
one line of text. Use `worktutor prepare ID --file -` to read private standard
input. No project file is required.

| Keys | Decision |
| --- | --- |
| `purpose`, `result` | Who needs what and where will it go? |
| `quantity`, `quality`, `evidence` | How much, to what standard and with what proof? |
| `target`, `resources`, `limits` | When is it due? What can the worker use? Where must work stop? |
| `authority`, `stop` | Who can decide or change what? Who can resolve a stop? |
| `prerequisites` | Which inputs or accepted results are needed? Use “None” if independent. |
| `assigner`, `assignee`, `verifier`, `acceptor` | Who assigns, delivers, checks and decides? Identify a self-check. |

Read the task before an edit. Preparation replaces its description, limits
and quality check. Carry forward relevant context. The project, ID, title,
priority and dependency links stay in place. Use `worktutor dep add A blocks B`
to enforce a dependency. A text prerequisite alone cannot block a claim.

## Link results

A parent can group work before the assignments are ready. For example,
a meeting plan can include a room comparison and an agenda. Each has its
own check. Only a required prior result needs a dependency. See
[the meeting example](README.md#group-related-work-and-set-the-order).

## Read the queue

| Status | Meaning |
| --- | --- |
| `captured` | A request needs terms. It cannot be claimed. |
| `deferred` | Wait until the selected UTC date. The order and dependency checks still apply. |
| `blocked` | A prepared order has an unfinished prerequisite. |
| `open` | The order is ready for selection. Check the grant and inputs. |
| `active` | A worker has a live claim. Its expiry is separate from the delivery target. |
| `review` | A result and evidence await a decision. |
| `closed` | Inspect history for the decision. A dismissed capture is also closed. |

Older free-text tasks stay visible in the backlog. Prepare them before a
new claim. Existing live claims, returns and closed tasks keep their state.
An edit that removes a required term takes an order out of the ready queue.
The v1 pilot keeps the named terms in a readable description and maps
`quality` and `limits` to the existing check and limits fields. Claim events
record the terms. Submission events keep the evidence across corrections.
Use matching clients and servers. Earlier clients can bypass the new rules.
