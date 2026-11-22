# AGENTS.md

Guidance for coding agents in this repository (`CLAUDE.md` is a link to this file). The knowledge lives in the README and CONSTITUTION files. This one only says where to start.

## Where to look

| Read | When the task involves |
|---|---|
| [README.md](README.md) | What Sauron is and its status; the modules and how they relate; the repository layout; the root `Makefile`; CI routing; the glossary. It links each module's README, which holds that module's commands, usage and **how any package works or where something lives** (**Architecture**) |
| [CONSTITUTION.md](CONSTITUTION.md) | **Writing or reviewing any code or test.** It holds the rules for every module (where code lives, dependency direction, how tests and mocks are written, comment style, tooling and pinning) and links each module's CONSTITUTION, whose rules add to it and win within that module |

Before changing code, read both, and the README and CONSTITUTION of the module you change: the README for where the change goes, the Constitution for how it must be written. When a change alters a fact or a rule, update the one file that holds it, and never copy it into another.

## For Claude only

- The user's skills and agents under `~/.claude/` apply. This is a personal project, so the `golang-personal-*` skills apply along with the unqualified base skills. A project-level `.claude/` would override them.
- The product specification is a claude.ai doc (linked from the README). Read it with the docs tools, never with a web fetch.
