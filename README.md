# WorkTutor Skills

Get more done with AI.

- **Work** (`$work`) carries one goal to a checked result. It uses the steps
  your goal needs and works within the limits you set.
- **Tutor** (`$tutor`) teaches you to direct and check AI work. It can guide
  practice on a real task and give feedback on your instructions and results.

You set the goal, the limits, and the authority. You decide whether the result
is useful. Both skills work without a WorkTutor account or an MCP connection.

## Install

In the workspace where you use your AI agent, run this command with Node.js
and npm available.

```sh
npx skills add worktutor/skills
```

Select `work` and `tutor`, then start a new agent session. If your host uses a
different skill command syntax, use its syntax. See the
[installation guide](docs/guides/installation.md) for host options.

## Start with one task

Give Work a goal, the context it needs, and a check for the result.

```text
$work compare vendors A, B, and C on price, support hours, and contract length.
Use the vendor websites and my budget note. Cite one source for each claim.
Do not contact the vendors.
```

Work reports its sequence and authority before substantial work. It checks the
result and reports the evidence. Use `$work help` to see what it can do.

When you want guided practice, send `$tutor` or ask a question about your work.

```text
$tutor help me check the vendor comparison against my request
```

Tutor can write a `$work` request for you to send. It leaves that decision to you.

## Project use

Work can read a project role from `docs/ROLE.md` and use local routines in
`docs/routines/`. It can use specialist skills that your host already exposes.
Your request still sets the goal and grants authority.

See the [skill package guide](skills/README.md) for the internal routes and the
[host compatibility guide](docs/reference/host-compatibility.md) for plugin
options.

## WorkTutor lessons

[WorkTutor AI](https://worktutor.ai) offers free lessons. If your host supports
remote Model Context Protocol (MCP) servers, use the optional
[WorkTutor server definition](docs/examples/worktutor.mcp.json).

## License

Jidoka Labs and licensed contributors authored these skills. The project uses
the [Apache-2.0 license](LICENSE). See the [attribution page](docs/reference/attribution.md)
for the source revision and the license notices for adapted material.
