# Use WorkTutor for a meeting

You arrange a meeting. You want to know what your assistant will do, what
it found, and which decision is yours. Use fictitious data for this test.

## 1. Start with no account

Install Node.js with npm. Open a terminal once. Run this command.

```sh
npx worktutor install
```

Look for Work and Tutor in a new AI chat. If your app has a different
skills folder, select it with `--dir PATH`. Try this request.

> $work Draft a meeting invitation for Friday at 10. Leave the room blank.
> Do not send it.

Check that you get a draft. Expect no sign-in, project file or task record.

## 2. See the plan

> $work Track a room comparison under Meetings in my local list. Use the
> two offers below. Return one table with the price and the seat count by
> Friday. I will choose. Spend up to ten minutes. Do not contact or book
> anyone. Stop if a price is missing. Cedar seats 10 for $80. Oak seats 14
> for $95. Show me the plan before you start.

Open the address from `worktutor ui`. Check the result, limits and evidence
requested. Expect one ready item and no booking.

## 3. Compare the return

> $work Do that comparison. Give me the evidence. Leave the choice to me.

Refresh the list. Expect one item for review. Compare the two prices with
the offers. No item is complete until you accept it.

> $work I accept the comparison. Close that order only.

Check the finished list. The result must stay available.

## 4. Try a lesson

Use `worktutor tutor` to see the free lessons. Use `worktutor tutor 1` to read one.

> $tutor Use the first WorkTutor lesson to help me improve my next request.
> You can look up that public lesson.

Check the source. No part of the meeting request goes to the lesson service.
If offline, use `worktutor tutor 1 --offline` for a short exercise. Tutor can also help from its own instructions.

## 5. Connect one account

Run `worktutor login`. Open the address it prints on this computer. Select
**Continue with Google** if available. Check the account and approve the
connection. Check that the local list has not moved.

> $work Add "Check room access" to my online Meetings list. Save the idea
> only. Do not contact anyone.

Look at **My work** on the site. Only the new idea belongs there.
Use `worktutor local list --all` to check the first order and `worktutor online list`
to check the second. Run `worktutor logout`. Check that local work still opens
and the online list requires a new connection.

## What the automatic test covers

Run `npm run cold` from the CLI source after `npm pack`. It starts an
isolated npm registry and a new home. It performs the install and the
task steps with fixed inputs. The website test runs the connected steps.
Use the chat prompts above for the separate human check. Never use real
customer data in a test.
