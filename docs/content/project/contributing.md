+++
title = "Contributing"
description = "Where each fact and each rule of Sauron's source tree lives, and the make commands that build, test and lint a module."
weight = 2

[extra]
kind = "narrative"
audience = ["developer"]
level = "reference"
+++

Sauron is a monorepo. Before you change something, this page tells you which file holds its fact or its rule, and how to run each module's commands.

## The modules

Sauron's source tree is three independent Go modules and the documentation site. {{ <ref id="ADR-0002" /> }} records why the CLI depends on the plugin SDK, never the reverse, and why the tests import neither.

| Module | What it is | Its facts | Its rules |
|---|---|---|---|
| `cli/` | the `sauron` binary | [CLI README](https://github.com/Delfimarime/sauron/blob/main/cli/README.md) | [CLI CONSTITUTION](https://github.com/Delfimarime/sauron/blob/main/cli/CONSTITUTION.md) |
| `plugin-sdk/` | the SDK for plugin authors | [Plugin SDK README](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md) | [Plugin SDK CONSTITUTION](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/CONSTITUTION.md) |
| `integration-test/` | black-box tests of the binary | [Integration tests README](https://github.com/Delfimarime/sauron/blob/main/integration-test/README.md) | [Integration tests CONSTITUTION](https://github.com/Delfimarime/sauron/blob/main/integration-test/CONSTITUTION.md) |
| `docs/` | this site | [Docs README](https://github.com/Delfimarime/sauron/blob/main/docs/README.md) | [Docs CONSTITUTION](https://github.com/Delfimarime/sauron/blob/main/docs/CONSTITUTION.md) |

The [root README](https://github.com/Delfimarime/sauron/blob/main/README.md) covers the whole source tree, and the [root CONSTITUTION](https://github.com/Delfimarime/sauron/blob/main/CONSTITUTION.md) holds the rules every module follows.

## Which file holds what

A fact or a rule has one home, and a change to it updates that file only:

| It is | It lives in | For example |
|---|---|---|
| an engineering fact: how a module is built, laid out, structured or developed | the module's README | the build and test commands, the package layout, the architecture of a module |
| a user-facing fact: what Sauron does and how you use it | one page of this site | the [glossary](@/concepts.md#glossary), the [configuration](@/use/configuration.md), the [language](@/use/writing-scenarios.md#the-language), the [commands and flags](@/use/commands.md#commands-and-flags), the [report and telemetry](@/use/report-and-telemetry.md), the [plugin contract](@/extend/plugin-contract.md) |
| a rule: what code, tests or pages must follow | a CONSTITUTION | the root CONSTITUTION for every module, a module's own for that module |

A README links the site page for a user-facing fact and does not copy it. A change to a command, a flag, a configuration key, a sentence rule, a report file, telemetry or the plugin contract updates the page of this site that holds it. Three rules say where your change goes, and this page does not restate them:

- [One file per fact or rule](https://github.com/Delfimarime/sauron/blob/main/CONSTITUTION.md#one-file-per-fact-or-rule), in the root CONSTITUTION: which file holds a fact or a rule, and what a change to it updates.
- [Precedence](https://github.com/Delfimarime/sauron/blob/main/CONSTITUTION.md#precedence), in the root CONSTITUTION: which constitution wins where.
- [Which source wins](https://github.com/Delfimarime/sauron/blob/main/docs/CONSTITUTION.md#which-source-wins), in the Docs CONSTITUTION: which source wins when a page of this site and a README differ.

## Commands

Run them from the root of Sauron's source tree. The root `Makefile` delegates `make <module>/<target>` to the module's own `Makefile`:

```sh
make cli/build
make plugin-sdk/test
make integration-test/test
make docs/build
```

Each module's README lists its targets: [CLI](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#commands), [Plugin SDK](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#commands), [Docs](https://github.com/Delfimarime/sauron/blob/main/docs/README.md#commands). The integration tests run the binary `make cli/build` produces, so build it first. [CI pipeline](@/project/ci-pipeline.md) says which target each CI job runs, and what a job checks beyond it.

{% <deep title="Exact rules"> %}
- [Precedence](https://github.com/Delfimarime/sauron/blob/main/CONSTITUTION.md#precedence): which constitution wins where.
- [One file per fact or rule](https://github.com/Delfimarime/sauron/blob/main/CONSTITUTION.md#one-file-per-fact-or-rule): where a change goes.
- [Commands in the root README](https://github.com/Delfimarime/sauron/blob/main/README.md#commands): how `make <module>/<target>` delegates.
- [Which source wins](https://github.com/Delfimarime/sauron/blob/main/docs/CONSTITUTION.md#which-source-wins): README and site.
{% </deep> %}
