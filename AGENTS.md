# AGENTS.md

Sauron: a Go multi-module repository with a web app that runs Gherkin scenarios against CI engines. `CLAUDE.md` links to this file, which only says where to look: the engineering facts live in the README files, the user-facing facts in the documentation site, and the rules in the CONSTITUTION files.

## Project map

| Module | What it is | Where its facts and rules live |
|---|---|---|
| `cli/` | the `sauron` binary | [cli/README.md](cli/README.md), [cli/CONSTITUTION.md](cli/CONSTITUTION.md) |
| `plugin-sdk/` | the SDK for plugin authors | [plugin-sdk/README.md](plugin-sdk/README.md), [plugin-sdk/CONSTITUTION.md](plugin-sdk/CONSTITUTION.md) |
| `integration-test/` | black-box tests of the binary | [integration-test/README.md](integration-test/README.md), [integration-test/CONSTITUTION.md](integration-test/CONSTITUTION.md) |
| `webapp/` | the web app: the React source of the pages `sauron` serves, built into the bundle the CLI embeds | [webapp/README.md](webapp/README.md), [webapp/CONSTITUTION.md](webapp/CONSTITUTION.md) |
| `docs/` | the documentation site (Zola): the product specification and the user-facing facts | [docs/README.md](docs/README.md), [docs/CONSTITUTION.md](docs/CONSTITUTION.md) |

[README.md](README.md) covers the whole repository: how the modules relate, layout, commands and CI routing.

<important if="you need to build, test, lint, generate or run anything">
The commands are in the root `Makefile` (`make <module>/<target>`), listed in the Commands section of [README.md](README.md) and in each module's README.
</important>

<important if="you are writing, changing or reviewing code or tests">
Read [CONSTITUTION.md](CONSTITUTION.md) and the CONSTITUTION of the module you change. A module's rules add to the root's and win inside that module.
</important>

<important if="you need to know where a change goes, how a package works or where something lives">
Read the Architecture section of the module's README.
</important>

<important if="a change alters a command, a flag, a configuration key, a sentence rule, a report file, telemetry or the plugin contract">
Update the page under `docs/content/` that holds it: [docs/README.md](docs/README.md) says which.
</important>

<important if="a change alters a documented fact or rule">
Update the one file that holds it. Never copy it into another file, this one included.
</important>

## For Claude only

<important if="you are writing or reviewing Go code">
The user's skills and agents under `~/.claude/` apply. This is a personal project, so the `golang-personal-*` skills apply, together with the unqualified base skills. A project-level `.claude/` would override them.
</important>

<important if="you need the product specification">
The specification is the documentation site under `docs/content/`: [docs/README.md](docs/README.md) says where each kind of page lives, and [docs/CONSTITUTION.md](docs/CONSTITUTION.md) how a page is written. It is the only specification.
</important>
