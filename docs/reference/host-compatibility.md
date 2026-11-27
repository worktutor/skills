# Host compatibility and package details

Status: Reference; host-specific runtime checks remain limited

Last reviewed: 2026-11-27

Use the [installation guide](../guides/installation.md) for the Codex plugin
or standalone skills.

## Public package shape

The repository contains two public Agent Skills:

```text
skills/work/SKILL.md
skills/tutor/SKILL.md
```

Tutor keeps its learning content and commands in its own `references/`
directory. The two `SKILL.md` files define the public entry points.

## Grok Build CLI

Start Grok from a local checkout:

```sh
grok --plugin-dir /path/to/skills
```

For a saved installation:

```sh
grok plugin install /path/to/skills --trust
grok plugin enable worktutor
```

To install from GitHub:

```sh
grok plugin install worktutor/skills --trust
grok plugin enable worktutor
```

Start a new session and select `work`. Native loading has not been checked for
this revision.

## Pi

From the target project, register the local checkout at project scope:

```sh
pi install -l /path/to/skills
```

To install from GitHub:

```sh
pi install -l git:github.com/worktutor/skills
```

Omit `-l` for a user-wide install. Start a new Pi session and ask it to use
`work`. Pi runtime behavior has not been checked for this revision.

## Package structure

```text
skills/work/SKILL.md             Public Agent Skill
skills/tutor/SKILL.md            Public WorkTutor learning skill
skills/tutor/references/         Internal learning commands and content
skills/README.md                 Package and maintenance guide
plugin.json                      Portable plugin metadata
.claude-plugin/plugin.json       Claude plugin metadata
.codex-plugin/plugin.json        Codex plugin metadata
.agents/plugins/marketplace.json Codex marketplace entry
.cursor-plugin/plugin.json       Cursor plugin metadata
.grok-plugin/plugin.json         Grok Build plugin metadata
package.json                     Pi package metadata
```

The package uses the [Agent Skills format](https://agentskills.io/specification).
The skills run without a build step, an account, or an MCP connection.

The `private: true` field in `package.json` prevents accidental npm
publication. It does not control GitHub visibility or prevent Pi installation
from Git.
