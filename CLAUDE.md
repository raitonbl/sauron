# CLAUDE.md

Guidance for Claude Code in this repository. The knowledge lives in two files. This one only says when to read which.

## Where to look

| Read | When the task involves |
|---|---|
| [README.md](README.md) | What Hecate is and its status; the repository layout; building, testing, linting, the SBOM, protobuf generation or a single test (**Commands**); configuration keys, flags, environment, engines and their selection, units of test and logs (**Using Hecate**); the scenario language and provider support; telemetry; **how any package works or where something lives** (**Architecture**); CI |
| [CONSTITUTION.md](CONSTITUTION.md) | **Writing or reviewing any code or test.** It holds what is allowed: layering and depguard, fx wiring, command and use-case shape, binding sentences, provider rules, how tests and mocks are written, comment style, tooling and pinning |

Before changing code, read both: the README for where the change goes, the Constitution for how it must be written. When a change alters a fact or a rule, update the one file that holds it, and never copy it into another.

## For Claude only

- The user's skills and agents under `~/.claude/` apply. This is a personal project, so the `golang-personal-*` skills apply along with the unqualified base skills. A project-level `.claude/` would override them.
- The product specification is a claude.ai doc (linked from the README). Read it with the docs tools, never with a web fetch.
