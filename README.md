<img src="assets/jidoka-work-system.png" alt="Jidoka Work System logo" width="96">

# WorkTutor

**Get more done with AI.**

WorkTutor helps you use the Jidoka Work System to plan, do, and check work
with AI. You set the goal and limits, and you decide when the result is ready.

| Skill | When to use it |
| --- | --- |
| [`$work`](skills/work/SKILL.md) | You have a result to deliver. Give Work the goal, context, limits, and a check. It carries out the task and shows the evidence. |
| [`$tutor`](skills/tutor/SKILL.md) | You want to learn how to direct or check AI work. Tutor helps you practise on a real task and gives you feedback. |

## Install

From the project where you want to use the skills, run this command with
Node.js and npm available.

```sh
npx skills add worktutor/skills
```

Select your agent and choose **work** and **tutor**. Start a new session after
installation. Use the skill command or picker that your agent provides.
Both skills work without a WorkTutor account or a WorkTutor MCP connection.

Browse both skills on [skills.sh](https://skills.sh/worktutor/skills).

### Install the WorkTutor plugin

Use the plugin to install both skills together. In Codex, add the WorkTutor
marketplace:

```sh
codex plugin marketplace add worktutor/skills
```

In the Plugins directory, select WorkTutor and install it. Start a new chat
and select the starter prompt to turn your notes into an action plan. The
plugin uses the same Work and Tutor skills as the standalone install.

In Claude Code, run this command inside a chat:

```text
/plugin install worktutor --marketplace worktutor/skills
```

### Choose what to install

| If you want to | Use |
| --- | --- |
| See which skills the repository contains | `npx skills add worktutor/skills --list` |
| Install one skill | `npx skills add worktutor/skills --skill work` |
| Install for a specific agent | `npx skills add worktutor/skills --agent claude-code` |
| Install for your user account across projects | `npx skills add worktutor/skills --global` |

Replace `work` with `tutor` to install Tutor alone. Repeat `--agent` to
install for more than one agent. Add `--copy` when your project needs
regular files.

### Install without the CLI

Download or clone the repository. Copy the complete [Work](skills/work) or
[Tutor](skills/tutor) folder to the location where your agent reads skills.
Keep each `SKILL.md` and its supporting files together. The skill folders
follow the [Agent Skills specification](https://agentskills.io/specification)
and need no build step.

See the [installation guide](docs/guides/installation.md) for plugin and
local checkout options.

## Try one task

Use **Work** when you want a checked result.

```text
$work Compare these three venues on capacity, cost, and access.
Use the venue websites and my event brief. Cite the source for each fact.
List any information you could not verify. Do not contact the venues.
```

Use **Tutor** when you want to practise how to check the result.

```text
$tutor Help me check the venue comparison against my event brief.
Give me one check to try, then give me feedback on what I find.
```

Tutor can prepare a Work prompt for you to send. You decide when to send it
and what the agent can do.

## Learn more

- [Free lessons on WorkTutor](https://worktutor.ai)
- [Skill package guide](skills/README.md)
- [Host compatibility](docs/reference/host-compatibility.md)
- [Optional WorkTutor MCP server](docs/examples/worktutor.mcp.json)

## Author and license

WorkTutor is by **Mike Hostetler**.

[Apache 2.0](LICENSE). See the [attribution page](docs/reference/attribution.md)
for contributor credits and source notices. The logo comes from the
[original skills repository](https://github.com/agentjido/skills/blob/main/assets/jido-work-system-logo-v1.png).
