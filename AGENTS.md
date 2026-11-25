# AGENTS.md

Sauron: a Go multi-module repository that runs Gherkin scenarios against CI engines. `CLAUDE.md` links to this file, which only says where to look: the knowledge lives in the README and CONSTITUTION files.

## Project map

| Module | What it is | Where its facts and rules live |
|---|---|---|
| `cli/` | the `sauron` binary | [cli/README.md](cli/README.md), [cli/CONSTITUTION.md](cli/CONSTITUTION.md) |
| `plugin-sdk/` | the SDK for plugin authors | [plugin-sdk/README.md](plugin-sdk/README.md), [plugin-sdk/CONSTITUTION.md](plugin-sdk/CONSTITUTION.md) |
| `integration-test/` | black-box tests of the binary | [integration-test/README.md](integration-test/README.md), [integration-test/CONSTITUTION.md](integration-test/CONSTITUTION.md) |
| `docs/` | the documentation site (Zola), the product specification | [docs/README.md](docs/README.md), [docs/CONSTITUTION.md](docs/CONSTITUTION.md) |

[README.md](README.md) covers the whole repository: status, how the modules relate, layout, CI routing and the glossary.

<important if="you need to build, test, lint, generate or run anything">
The commands are in the root `Makefile` (`make <module>/<target>`), listed in the Commands section of [README.md](README.md) and in each module's README.
</important>

<important if="you are writing, changing or reviewing code or tests">
Read [CONSTITUTION.md](CONSTITUTION.md) and the CONSTITUTION of the module you change. A module's rules add to the root's and win inside that module.
</important>

<important if="you need to know where a change goes, how a package works or where something lives">
Read the Architecture section of the module's README.
</important>

<important if="a change alters a documented fact or rule">
Update the one file that holds it. Never copy it into another file, this one included.
</important>

## For Claude only

<important if="you are writing or reviewing Go code">
The user's skills and agents under `~/.claude/` apply. This is a personal project, so the `golang-personal-*` skills apply, together with the unqualified base skills. A project-level `.claude/` would override them.
</important>

<important if="you need the product specification">
The specification is being written as the documentation site under `docs/content/`; [docs/README.md](docs/README.md) says where each kind of page lives. Its requirements are reverse-engineered (`reviewed = false`) until they are reconciled with the original specification, the claude.ai doc "Sauron: product specification" (https://claude.ai/artifact/UENjj4ZPWKSWyMqBXUKQyJ), which seeds them. Read that doc with the docs tools, never with a web fetch.
</important>
