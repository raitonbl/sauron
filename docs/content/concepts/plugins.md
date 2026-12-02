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
- **It is not a built-in integration.** Sauron's integrations with GitLab, GitHub and Argo Workflows are built in; {{ <ref id="ADR-0005" /> }} records that a plugin runs out of process over gRPC and adds sentences.
- **It is not declared by the environment.** Only the configuration, or `--set`, declares a plugin.

## How Sauron starts and calls it

The operator declares the plugin under `plugins` in the configuration, with the `file` that holds your binary and, optionally, its `settings`. When a command that needs the sentences starts, Sauron launches every declared plugin, reads its sentences and the schema of its settings, checks the settings against it, and, only to run scenarios, configures the plugin once with the settings that passed. {{ <ref id="ADR-0007" /> }} records this order; [The order of the calls](@/reference/plugin-contract.md#protocol) lists it, and [Hosting plugins](@/concepts/architecture/sauron-cli/hosting-plugins.md) says which command does each stage.

When a step matches one of your sentences, Sauron checks each value against its placeholder's type and calls the operation with the values, a snapshot of the scenario's values, its files by path and, when recorded, its Git ref and workflow run. An error in the response fails the step; its changes to values, then to files, are applied in order before the step ends, so a later step reads what an earlier one set. When the command ends, Sauron closes the plugin.

A plugin gets none of Sauron's environment: a value reaches it only as a setting. What it logs and traces comes back through Sauron, as [Telemetry](@/reference/telemetry.md#logs) says.

## What's next

- [Build a plugin](@/tutorials/build-a-plugin.md), a tutorial.
- [Plugin SDK](@/reference/plugin-sdk.md), the SDK's packages.
- [Plugin contract](@/reference/plugin-contract.md), what Sauron and a plugin agree on.
