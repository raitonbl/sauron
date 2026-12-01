+++
title = "Plugins"
description = "What a plugin is, what it adds to the language, and how Sauron starts it, checks its settings, calls its operations and closes it."
weight = 50

[extra]
kind = "concept"
audience = ["plugin-author", "developer"]
+++

A plugin is a binary you build with the plugin SDK. It adds sentences that check an external system; Sauron starts it, reads its sentences and calls it when a step matches one.

A plugin lets a scenario check something Sauron does not know about: an external system that a CI workflow acted on. You write the plugin in Go with the plugin SDK, the operator declares the binary in the configuration, and the sentences it adds join Sauron's language. {{ <ref id="FEAT-05" /> }} shows what the operator sees.

## What a plugin adds {#what-a-plugin-adds}

A plugin adds sentences, and nothing else. A sentence is written as the scenario writes it, with placeholders for its values, such as `the greeting "{string}" should be polite`. Each one names the operation that checks it, and gives a description and an example.

- **Its sentences read `Then`.** A plugin checks, it does not act, so `sauron show vocabulary` always lists a plugin's sentences with the keyword `Then`, and the plugin's name as their source.
- **It is not a built-in integration.** Sauron's integrations with GitLab, GitHub and Argo Workflows are built in; {{ <ref id="ADR-0004" /> }} records that a plugin runs out of process over gRPC and adds sentences.
- **It is not declared by the environment.** Only the configuration, or `--set`, declares a plugin.

## How Sauron starts and calls it

1. The operator declares the plugin under `plugins` in the configuration, with the `file` that holds your binary and, optionally, its `settings`.
2. When `run`, `validate`, `show vocabulary`, `export vocabulary` or a web app execution starts, Sauron launches every declared plugin and reads its sentences and the schema of its settings. It sends no setting yet.
3. `run` and `validate` check the settings against the schema; the vocabulary commands check none. {{ <ref id="ADR-0005" /> }} records this order.
4. Only `run` then configures the plugin, once, with the settings that passed. `validate` never configures one.
5. When a step matches one of your sentences, Sauron checks each value against its placeholder's type and calls the operation with the values, a snapshot of the scenario's values, its files by path and, when recorded, its Git ref and workflow run.
6. The operation answers with a response. An error in it fails the step; the changes to values, then to files, are applied in order before the step ends, so a later step reads what an earlier one set.
7. When the command ends, Sauron closes the plugin.

A plugin gets none of Sauron's environment: a value reaches it only as a setting. The lines an operation logs with the SDK's logger carry the scenario's trace id, so Sauron writes them, masked, with its own and, in `run`, in that scenario's `logs.jsonl`; once the plugin serves, Sauron discards anything else it writes to its error output. When Sauron records traces, the spans the plugin ends are relayed through Sauron.

## What's next

- [Build a plugin](@/tutorials/build-a-plugin.md), a tutorial.
- [Plugin SDK](@/reference/plugin-sdk.md), the SDK's packages.
- [Plugin contract](@/reference/plugin-contract.md), what Sauron and a plugin agree on.
