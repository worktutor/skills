# Choose whether to connect

Use a clean test account. Have one local task named “Check the guest list”.
Use only fictional data. Stop if a screen shows an unexpected account or
asks for access to mail, contacts or documents.

## Try a lesson first

1. Run `worktutor tutor`. Pick the first lesson with `worktutor tutor 1 --verbose`.
2. Check that the lesson has a title, body and a link to its source.
   The diagnostic output should show `list_lessons` and `get_lesson` with
   status 200. It must omit lesson content, private work and credentials.
3. Open the lesson link. Choose whether to save completion. Reading the
   lesson alone must leave progress unchanged. Saving should add one
   completion. Remove that completion and check that the list is empty.

## Check the default

Run `worktutor sync status`. Expect **Sync off**. Do not continue with a home
folder that contains personal work.

## Decline a connection

1. Run `worktutor login`. Open the address on the same computer and sign in.
2. Check the email and access description. Choose **Cancel**.
3. Run `worktutor online list`. It should ask for a connection.
4. Run `worktutor local list`. The guest list task should still be there.

## Connect and compare

1. Run `worktutor login` again. Choose **Continue with Google** when prompted.
   For an existing email account, first sign in by email. Link Google
   under **My work → Account and connections**.
2. Choose **Connect my list**. Open **My work**. No local work should appear.
3. Ask your agent to create an online room comparison with the terms from
   [the meeting script](first-run.md). Ask it to wait for your approval
   before it starts. Look for the result you requested under **Plan**.
4. Ask the agent to do the comparison and return the two prices and seat
   counts. Refresh the page. Choose **See what needs my review**.
5. Read **Plan** and **Return** side by side. Ask for a correction if a
   price is missing. An agent must never approve its own return.
6. Choose a website project name. Check that the local folder name stays
   private. Sign out of the website. Check that the board requires sign-in.
7. In this test home only, run `worktutor sync on`. Sign in again and refresh
   **My work**. Find the guest list task. Check for **Read-only copy**.
   Add a note on this computer. Check that it appears once on the site.
8. Run `worktutor sync off`. Create another local task. Refresh the website.
   The guest list task should remain. The new task should be absent.
9. Run `worktutor logout` on the computer. Check that the local task still opens
   and that the online command no longer has access.

## Check an interrupted session

Stop the connection before approval. Start a fresh request. An old approval
must not authorize the new request. If the network is unavailable, local
work and the installed Tutor guidance must remain available. An online
command must never write the task to another list.
