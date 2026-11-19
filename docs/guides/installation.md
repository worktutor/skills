# Install Work and Tutor

Status: Current

Last reviewed: 2026-11-09

## 1. Install the skills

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

Work uses the skills that the host exposes for the current session. Install a
private or team skill through the host's normal user or project skill location.
Work does not keep a separate skill registry or scan the filesystem for skills.

## 2. Start an agent session

Start a new session if your host requires it. Ask the agent to confirm that
`work` and `tutor` are available. Skill invocation syntax depends on the host.

## 3. Give Work a goal

Provide the source material and the result you need. For example:

```text
$work turn these source notes into a decision brief and check its claims
```

The internal Katas are not separate commands. State the result that you need in
the `$work` request.

## Other install options

To select a host in the command:

```sh
npx skills add worktutor/skills --agent codex
```

Use `--agent claude-code` or `--agent cursor` for those hosts.

To install from a local checkout, replace `/path/to/skills` with its path:

```sh
npx skills add /path/to/skills
```

See [host compatibility](../reference/host-compatibility.md) for alternative
host instructions, package structure, and known verification limits. Included
plugin manifests do not establish tested runtime support for each host.
