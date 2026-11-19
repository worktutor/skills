# WorkTutor skills

This directory contains two discoverable Agent Skills:

```text
skills/work/SKILL.md
skills/tutor/SKILL.md
```

Invoke Work with `$work` and a normal-language goal. Work routes work through
internal Kata contracts below `skills/work/references/katas/`. Detailed methods
and their required source notices are below
`skills/work/references/methods/`.

Internal Katas and methods are not separate Agent Skills or public commands.
Invoke Tutor with `$tutor` for guided learning. Its internal commands, lessons,
and concepts are not separate Agent Skills. Do not add another public package
without a new product and library decision.

## Package layout

```text
skills/work/
├── SKILL.md
├── agents/
└── references/
    ├── katas/
    └── methods/
skills/tutor/
├── SKILL.md
└── references/
    ├── commands/
    └── learning/
```

Read `SKILL.md` first. It owns routing, authority, continuation, and final
integration. Read one Kata only after routing selects it. Read one detailed
method only when that Kata selects its branch.
