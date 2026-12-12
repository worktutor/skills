# WorkTutor host checks

Local preview 0.9.0. Checked on December 12, 2026.

The repository is [worktutor/skills](https://github.com/worktutor/skills).
There are two source folders, [Work](../../skills/work) and
[Tutor](../../skills/tutor). Each has one `SKILL.md`. No install starts
tracking, signs in or connects to a task store. The optional command
package reads these same folders during the build.

## Checks with installed hosts

The [host checks](../../test/compatibility/hosts.cjs) use disposable homes.
They test installation or discovery on macOS. Only the Pi test runs a
request through the host. It uses a local test model with a fixed reply.

| Host | Source | Observed result |
| --- | --- | --- |
| Codex | `.agents/plugins/marketplace.json` and `.codex-plugin/plugin.json` | Added the marketplace, enabled the plugin and checked both installed files. |
| Claude Code | `.claude-plugin/` | Validated the manifests and installed both skills from the local marketplace. |
| Grok Build | `.grok-plugin/` | Validated the manifest and installed by name from the marketplace. Git mapped the repository URL to a local test copy. |
| Gemini CLI | `gemini-extension.json` | Linked the extension and found both enabled skills. |
| Pi | `package.json` → `pi.skills` | Found both skill commands. Loaded each separately in an empty home with no WorkTutor commands, account, MCP, task database or sibling skill. The test model received the request and the correct instructions. |

The tests do not assess model answers, public marketplace listings or
installation from a published npm release.

## Manifest checks

The [package checks](../../test/compatibility/package.test.mjs) check
the metadata and links. These hosts still need a native runtime check.

| Host | Entry |
| --- | --- |
| Cursor | `.cursor-plugin/plugin.json` |
| [Antigravity](https://antigravity.google/docs/build-plugins/) | `.antigravity-plugin/plugin.json` |
| Devin | `.devin-plugin/plugin.json` |
| [Kimi Code](https://www.kimi.com/code/docs/en/kimi-code-cli/customization/plugins.html) | `.kimi-plugin/plugin.json` and `.kimi-plugin/marketplace.json` |
| Oh My Pi | `.omp-plugin/marketplace.json` with the compatible root plugin and skills directory |

## Standalone installation

Use the [Agent Skills installer](https://github.com/vercel-labs/skills/blob/main/docs/agents.md).
For example, from this checkout, run `npx skills add . --skill work --agent github-copilot`.
Use `--skill tutor` for Tutor alone. Another host can read a complete skill
folder from its own skills directory. See the [installation guide](../guides/installation.md).

The installer check used version 1.10.1 to copy both skills for each target
below. It compared the installed files. It did not launch those applications.

| Host | Installer target | Project folder |
| --- | --- | --- |
| GitHub Copilot, OpenCode, Cline, Factory Droid | `github-copilot`, `opencode`, `cline`, `droid` | `.agents/skills/` |
| Cursor, Codex, Gemini CLI | `cursor`, `codex`, `gemini-cli` | `.agents/skills/` |
| Windsurf, Kiro CLI | `windsurf`, `kiro-cli` | `.windsurf/skills/`, `.kiro/skills/` |
| Hermes Agent, Qwen Code | `hermes-agent`, `qwen-code` | `.hermes/skills/`, `.qwen/skills/` |
| Claude Code, Devin, Grok Build | `claude-code`, `devin`, `grok` | `.claude/skills/`, `.devin/skills/`, `.grok/skills/` |

## Repeat the checks

Run from the root on macOS or Linux. The host checks require the selected
client on PATH. Set `SKILLS_BIN` to an installed Agent Skills command to
include the standalone installer. Run a subset with the host names shown.

```sh
npm pack --offline
WT_TEST_BIN="$PWD/dist/worktutor" npm test
npm run test:hosts -- codex claude grok gemini pi
SKILLS_BIN=/path/to/skills npm run test:hosts -- skills
```

For Grok, use `grok plugin marketplace add worktutor/skills` and
`grok plugin install worktutor` after the update is available. For Pi,
use `pi install -l /path/to/checkout`. Use `gemini extensions link /path/to/checkout`
for a local Gemini check. Restart the host after installation.

The native metadata follows patterns in [Superpowers](https://github.com/obra/superpowers)
and [Compound Engineering](https://github.com/EveryInc/compound-engineering-plugin).
The [Impeccable launcher](https://github.com/pbakaus/impeccable/blob/main/package.json)
is a reference for the single npm entry point.
