---
name: speedrun
description: "Use only when the user selects Speedrun. Finish the goal as fast as possible with zero extra checks by default."
---

# Speedrun

Take the text after `$work speedrun` as the goal. If it is empty, use the
current goal. Ask only if you cannot identify the goal.

1. Start the shortest path to the complete result. Make reasonable,
   reversible assumptions. Keep the scope and authority of the request.
2. Start independent work in parallel when it saves time. Keep dependent
   steps in order. Delegate only with permission.
3. If an attempt fails, use the failure information to fix it or try
   another approach. Continue all work that can proceed.
4. Return the result as soon as it meets the goal. Stop early only when
   no authorized action can make progress. State the blocker and the
   smallest action or decision needed to continue.

## Check

**Run zero extra checks by default.** Compare the result with the goal
using evidence already available from the work. Skip routine rereads,
test runs, builds, reviews, and requests for confirmation.

Keep required safeguards and checks, including checks the user requests.
Otherwise, run a check only if you cannot tell whether the goal is met
without it. Choose the fastest check that answers that specific question.
Stop checking as soon as you have the answer.

For example, if the goal is to export a report and the export returns
the saved path, give the path. If the goal requires exactly 50 rows and
the export omits the count, count the data rows.

Keep the reply short. State material assumptions and limits. Claim only
what the evidence shows.
