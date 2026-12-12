# First use checks

Use [the meeting script](first-run.md) for the human check. Have a person
who does not write software try it. Record what they expected, where they
stopped, and which decision they could make from the evidence. Never record
their private request, chat, sign-in link, codes or tokens.

## Start clean

Build once in the repository root. The build needs Go, Node.js and the Work
and Tutor source directories. The person who installs it needs only Node.js
and npm. The package is private. The plain npm command is a test target
until the package is published.

```sh
npm pack
npm run cold
sh test/ux/linux.sh
```

The first check runs on the host. The second uses Docker with a read-only
Linux container, a temporary home and no external network. The test starts
a registry on the loopback address, serves only the new archive, and invokes
`npx worktutor install` twice. The test sets npm to accept its own archive.
It never runs a package from the public registry. It checks both installed
commands and skills, then works from an empty directory with spaces in its
name. It deletes the temporary home on exit.

Expected results

1. Installation needs no account, Git checkout, database or AGENTS.md.
2. A title creates an idea. A complete work order makes it ready.
3. The agent claims one order and submits a comparison. Review shows the
   evidence without the claim secret.
4. The owner accepts that order. Online access still requires sign-in.

## Try another computer

Use `npm run kit` after building. Move the resulting test kit only to a
machine approved for testing. It includes the npm archive and a small
test runner. It contains no private site source or account data.

Use a clean Windows, macOS or Linux machine with Node.js and npm.
Extract the kit. Run the following command from its root. The same
command works in PowerShell and a Unix shell.

```sh
node test/ux/cold.cjs
```

Check each platform on its actual CPU before a public release. Record OS,
CPU, Node and npm versions, archive checksum, exit status and the PASS
lines. Building an executable alone cannot verify installation. A new terminal must resolve `worktutor`. If `wt` already exists, it must stay unchanged. On Windows also
check the npm folder in the user's PATH.

## Check the website locally

From the CLI checkout, give the test runner the private application
directory. Use a local test database with the migrations applied. The
runner uses the site's pinned tools when mise is available.

```sh
npm run cold -- --site "$SITE_CHECKOUT"
```

This repeats the clean install and passes the installed command to the
website test. A temporary server handles real CLI requests. A local
test double signs a Google identity response. No external account is used.

Expect a public lesson before login, a sign-in and a separate approval.
The online list starts empty. The plan appears before a claim. The return
appears under review. The local task stays on the computer until sync is on. The test checks that a copy cannot be claimed on the site. It also checks that a new task stays local after sync is off. Reading a
lesson or finishing a task must leave lesson progress unchanged. Logout
must revoke the connection and keep the local task.

## Check a real website before launch

Use an approved test deployment and test Google account. Check the
registered callback and exact host in the private setup guide. Run the
steps in [the connection script](connection.md). A local test double
cannot verify the Google consent screen, DNS, HTTPS or a deployed build.
