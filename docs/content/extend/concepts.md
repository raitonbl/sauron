+++
title = "What a plugin is"
description = "A plugin is a binary you build with the plugin SDK. It adds sentences that check an external system; Sauron starts it, reads its sentences and calls it when a step matches one."
weight = 1

[extra]
kind = "narrative"
audience = ["plugin-author", "developer"]
level = "detail"
+++

A plugin lets a scenario check something Sauron does not know about: an external system that a CI workflow acted on. You write the plugin in Go with the plugin SDK, the operator declares the binary in the configuration, and the sentences it adds join Sauron's language. {{ <ref id="FEAT-05" /> }} shows what the operator sees.

{% <takeaways> %}
- A plugin is a separate binary that adds sentences; it checks and does not act.
- Sauron reads its sentences and the schema of its settings first, and configures it only to run scenarios.
- Everything a plugin knows about a scenario arrives in the call, and it changes the scenario only through its response.
{% </takeaways> %}

## What you need

- The plugin SDK, the Go module `github.com/delfimarime/sauron/plugin-sdk`.
- A `sauron` binary, to declare the plugin in its configuration and run your scenarios.

## What a plugin adds

A plugin adds sentences, and nothing else. A sentence is written as the scenario writes it, with placeholders for its values, such as `the greeting "{string}" should be polite`. Each one names the operation that checks it, and gives a description and an example.

- **Its sentences read `Then`.** A plugin checks, it does not act, so `sauron vocabulary` always lists a plugin's sentences with the keyword `Then`, and the plugin's name as their source.
- **It is not a provider.** {{ <ref id="ADR-0004" /> }} records that a plugin runs out of process over gRPC and adds sentences.
- **It is not declared by the environment.** Only the configuration, or `--set`, declares a plugin.

## How Sauron starts and calls it

1. The operator declares the plugin under `plugins` in the configuration, with the `file` that holds your binary and, optionally, its `settings`.
2. When `run`, `validate` or `vocabulary` starts, Sauron launches every declared plugin and reads its sentences and the schema of its settings. It sends no setting yet.
3. `run` and `validate` check the settings against the schema; `vocabulary` checks none. {{ <ref id="ADR-0005" /> }} records this order.
4. Only `run` then configures the plugin, once, with the settings that passed. `validate` never configures one.
5. When a step matches one of your sentences, Sauron checks each value against its placeholder's type and calls the operation with the values, a snapshot of the scenario's values, its files by path and, when recorded, its Git ref and workflow run.
6. The operation answers with a response. An error in it fails the step; the changes to values, then to files, are applied in order before the step ends, so a later step reads what an earlier one set.
7. When the command ends, Sauron closes the plugin.

A plugin gets none of Sauron's environment: a value reaches it only as a setting. The lines an operation logs with the SDK's `extension.Logger(ctx)` carry the scenario's trace id, so Sauron writes them, masked, with its own and, in `run`, in that scenario's `logs.jsonl`; once the plugin serves, any other write to its error output is lost. When Sauron records traces, the spans the plugin ends are relayed through Sauron.

## What you get

A binary that you build once, and that an operator declares like this:

```yaml
apiVersion: sauron.delfimarime.github.io/v1alpha1
kind: Configuration
spec:
  plugins:
    greeter:
      file: greeter
      settings:
        salutation: Good morning
```

Its sentences are in `sauron vocabulary`, and a scenario uses them like any other. [Sauron plugin](@/architecture/containers/sauron-plugin.md) shows the plugin in the architecture, and [Serving a plugin call](@/architecture/containers/sauron-plugin/serving-a-plugin-call.md) follows one operation from the matching step to the applied response.

Next, [A minimal plugin](@/extend/minimal-plugin.md) builds one, and [Sentences](@/extend/sentences.md) goes through how a sentence is written.

How Sauron starts a plugin and calls it, the handshake and its version, and how spans and log lines reach Sauron are told call by call on [The protocol](@/extend/protocol.md). Which SDK version a plugin requires is on [Versions and releases](@/extend/versioning.md). The settings a plugin takes are declared in a schema, which Sauron checks before it sends them: see [Settings](@/extend/settings.md).

{% <deep title="Exact rules: the READMEs"> %}
The source of truth is the READMEs:

- [Sauron plugin SDK](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md) and its [Packages](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#packages): what a plugin author imports and what each package holds.
- [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration): `plugins`, what each command does with them, the check and the variables.
- [Plugins](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#plugins-internalintegrationplugin): how Sauron launches, checks and configures a plugin, and how its logs and spans reach Sauron.
- [Protocol](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#protocol): the order of the calls and the relay of traces.
{% </deep> %}
