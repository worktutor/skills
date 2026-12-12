# Install Work and Tutor

Status: Current

Last reviewed: 2026-12-12

The [command package](../../cli/README.md) is optional. It can install
both skills with the local board. The steps below install the skills
without the command package. Use one installation path per host.
See [host checks](../reference/host-compatibility.md) for test results.

## Install the WorkTutor plugin

Use one of the plugin install paths in the [README](../../README.md#install-the-worktutor-plugin).
The plugin supplies both Work and Tutor. Start a new session after installation.

## 1. Install standalone skills

Use a terminal with Node.js and npm available. Open the workspace where you
want to use Work, then run:

```sh
npx skills add worktutor/skills
```

Select your agent host when prompted. Install `work` for general work and
`tutor` for guided learning. They are the two public Agent Skills in this
package.

## Review the trust boundary

Skills are agent instructions and can include scripts or supporting files.
Treat an installed skill pack like installed software:

1. Review `skills/work/SKILL.md`, `skills/tutor/SKILL.md`, and their support
   files.
2. Use a reviewed release or source revision for team deployment.
3. Confirm the requested file, command, network, and account access before use.
4. Require explicit approval for writes, publication, deletion, purchases, or
   other high-impact actions.
5. Review each private or third-party skill before you install or enable it.
   Work does not validate skills supplied outside this package.

Work runs without a WorkTutor account or an MCP connection. A host, model
provider, installer, or tool can have its own data and network behavior.
Review those systems separately.

## 2. Start an agent session

Start a new session if your host requires it. Ask the agent to confirm that
`work` and `tutor` are available. Skill invocation syntax depends on the host.

## 3. Give Work a goal

Provide the source material and the result you need. For example:

```text
$work turn these source notes into a decision brief and check its claims
```

State the result that you need and how to check it.

## Other install options

To select a host in the command:

```sh
npx skills add worktutor/skills --agent codex
```

Use `--agent claude-code` for Claude Code or `--agent antigravity` for
Antigravity.

To install from a local checkout, replace `/path/to/skills` with its path:

```sh
npx skills add /path/to/skills
```

See [host compatibility](../reference/host-compatibility.md) for alternative
host instructions, package structure, and known verification limits. Included
plugin manifests do not establish tested runtime support for each host.
