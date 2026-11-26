+++
title = "Sauron plugin"
description = "A Sauron plugin in depth: a process of its own that adds sentences checking an external system, its settings and their schema, what each command does with it, and the protocol."
weight = 3

[extra]
kind = "view"
audience = ["product-owner", "operator", "developer", "plugin-author", "security"]
level = "detail"
view = "c2"
diagram = "c2-sauron-plugin"
+++

A Sauron plugin is a binary built with plugin-sdk that adds sentences to Sauron's language, so a scenario can check an external system a CI workflow acted on. This page shows what a plugin relates to, then goes through its process, its sentences and settings, what each command does with it, what it sends back, the protocol, and one plugin call from launch to a step. The SDK README's [A minimal plugin](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#a-minimal-plugin) shows how to write one; its packages are under [Components](#components).

{{ <diagram src="c2-sauron-plugin" alt="The plugin author builds the Sauron plugin with Go and plugin-sdk. Inside the Sauron boundary, the Sauron CLI starts, configures and calls the plugin over go-plugin and gRPC, and the plugin returns its results and sends its spans and log lines back. The CLI starts and follows workflows on the CI Workflow Engine, whose workflows act on an external system; the plugin reads, with its own client, what its sentences check on that external system." /> }}

The plugin author builds the plugin, and the operator declares it in the configuration. The Sauron CLI starts it as a child process, reads its sentences and the schema of its settings, configures it with the checked settings and calls the operation behind a step; the plugin returns each result and sends its spans and log lines back. A scenario's workflow, which the CLI starts and follows on the CI Workflow Engine, acts on the external system: that is the CI's doing, and Sauron only observes it. The plugin reads, with its own client, the side effects its sentences check. A plugin checks; it does not act.

| Element | Type | Role | Details |
|---|---|---|---|
| {{ <ref id="ctx.pluginauthor" /> }} | Person | Builds the plugin | Go and plugin-sdk; declares its sentences and the schema of its settings |
| {{ <ref id="ctr.cli" /> }} | Container | Starts, checks, configures and calls the plugin | Go. See [Sauron CLI](@/architecture/containers/sauron-cli.md) |
| {{ <ref id="ctr.plugin" /> }} | Container | Carries out the steps its sentences match | Go, plugin-sdk, go-plugin over gRPC. A child process of the CLI |
| {{ <ref id="ctx.ciengine" /> }} | External system | Runs the workflow that acts on the external system | Started and followed by the CLI, never by the plugin |
| {{ <ref id="ctx.external" /> }} | External system | What the workflow acts on and the plugin checks | Reached by the plugin's own client, with what its settings give it |

## A process of its own

- **Declared by name.** Every plugin is declared under `plugins.<name>` in the configuration, with a `file`, absolute or relative to `<home>/plugin/`, that must exist and be executable, or every command that launches the plugins fails, naming the plugin. Plugin names and setting keys reach the plugin in lower case.
- **None of Sauron's environment.** The CLI starts the binary through go-plugin with none of its own environment, `OTEL_*` included. The plugin has its own network and gets neither Sauron's HTTP client nor anything under `http` or `archive`: what it needs, an address or a token, reaches it only as a setting.
- **A handshake.** The two sides agree on protocol version 5 before anything else; a host of another version is refused there.
- **Its lifetime.** The plugins launch concurrently when a command's application starts, at most `execution.concurrency` at once, and every launched plugin is closed when the application stops, configured or not.

## Sentences and the settings schema

A plugin declares its sentences and the schema of its settings before it gets any setting, and both are the same whatever the settings.

- **A sentence** is an expression, with a description and an example that `sauron vocabulary` shows, and the full gRPC path of the operation that carries it out. A plugin's sentence is always listed with the keyword `Then`, and a table it takes lists no columns.
- **Its values** are checked against their types, dynamic values filled first, before the plugin is called. A sentence may name a custom type the configuration defines under `types`; one that names a type the configuration does not define fails every command that launches the plugins, naming the plugin and the sentence. The plugin receives the base value: a string, an int64, a float64 or a bool.
- **The schema** gives each setting its type (string, number, bool, list of strings, or object with its own attributes), whether it is required, whether it is sensitive, and a description. Only a string, a number or a bool may be sensitive. A schema that breaks the SDK's rules fails the launch, naming the plugin, in every command.

The rules are in the SDK README's [Settings schema](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#settings-schema) and [Describing a sentence](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#describing-a-sentence).

## Settings

- **From the configuration.** `plugins.<name>.settings` holds them, and `--set plugins.<name>.settings.<key>=<value>` overrides one. Text is parsed to the declared type, whatever its source, and nothing has a default.
- **From the environment.** A string, number or bool setting may be set by `SAURON_PLUGIN_<NAME>_<PATH>`, the plugin's name and the setting's dotted path in upper case (`vault`'s `auth.token` is `SAURON_PLUGIN_VAULT_AUTH_TOKEN`). It wins over the configuration. A list is set only in the configuration.
- **Sensitive** settings come only from their variable, and their values are masked in every output. One found in the configuration is refused, and its value is masked all the same.
- **The check** reports every failure, then fails the start before any feature file is read: first each variable two settings share or that names no setting of a declared plugin, then, by plugin and path, each unknown attribute, value of another type, sensitive setting in the configuration and absent required setting. No diagnostic prints a value.

Every diagnostic is in the CLI README's [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration) (`plugins`).

## What each command does

| Command | Launches, reads the sentences and schema | Reads `SAURON_PLUGIN_*`, checks the settings, masks the sensitive ones | Configures | Calls operations |
|---|---|---|---|---|
| `run` | yes | yes | yes, before any scenario | for each step a plugin's sentence matches |
| `validate` | yes | yes, but a required sensitive setting may be absent | no | no |
| `vocabulary` | yes | no | no | no |
| `version` | no | no | no | no |

`validate` also checks each literal value of a plugin's sentence against its type. Because `run` configures every plugin before any scenario, a plugin that refuses its settings fails the run at once; because `vocabulary` checks nothing, a setting a plugin would refuse, or a stale variable, does not stop it.

## Spans and log lines back

**Spans.** When `run` records traces, configuring the plugin also hands it a channel back to Sauron. The plugin continues Sauron's trace from each call and sends each span as it ends, with no retries. Sauron ends those spans as its own: they land in the scenario's `traces.jsonl` and, with `OTEL_TRACES_EXPORTER=console`, on the error output. A plugin sends no span before it is configured, so its launch is not traced by it.

**Log lines.** A line an operation writes with the SDK's logger reaches Sauron through go-plugin and is written with Sauron's own lines: at `log.level`, masked, and in `run`, in the `logs.jsonl` of the scenario whose trace it carries. A line with no trace, a panic for instance, goes to the run's file once the run has started; the lines of the plugin's start-up come before the run's file opens, so only the error output has them. Once the plugin serves, any other write to its error output is lost. A plugin gets no level setting: Sauron drops the lines below its own.

## The protocol

The contract is one gRPC service, `sauron.extension.v1.ExtensionService`, in [extension.proto](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/api/sauron/extension/v1/extension.proto), served over go-plugin. The calls come in the order Terraform reads a provider's schema before it configures it:

1. After the handshake, `Capabilities` returns the sentences and the settings schema, with no settings. Every command that needs the sentences makes this call.
2. Sauron checks the settings against the schema, with no call to the plugin.
3. Only to run scenarios, `Configure` sends the checked settings once, with where to send spans; the settings the plugin rejects come back as diagnostics, and the first plugin that refuses its settings fails the start.
4. Each operation is an RPC of the plugin's own service that the sentence names by its full path. It receives the step's values, a snapshot of the scenario's values, its files by path with their folder, and the last Git reference and workflow run when known. It returns the changes to the values, then to the files, which Sauron applies in order before the step ends, and an error, which fails the step. Until `Configure` succeeds, the operations answer `FAILED_PRECONDITION`.

An operation sees the scenario only by snapshot and path, and changes it only through its response. The protocol's versions are in the SDK README's [Protocol](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#protocol).

## A plugin call

{{ <diagram src="seq-plugin-call" alt="A sequence over time between the Sauron CLI and a Sauron plugin, in three stages at start. Launch: the plugin registry launches the plugin as a task of the pool; the launcher starts the binary with none of Sauron's environment and shakes hands over go-plugin at protocol version 5. The registry asks the extension client for the capabilities, which the plugin's extension answers from its Factory with no settings: the sentences and the settings schema; a schema the host refuses fails the launch. Settings, for validate and run, once every plugin launched: the registry matches every SAURON_PLUGIN_* variable to an attribute, checks each plugin's settings against its schema, lays the variables' values over them, checks the required attributes and adds every sensitive value to the secret mask. Configure, for run only: the registry configures the plugin with its resolved settings; the client serves the OTLP trace service on a broker ID and sends Configure with the settings and that ID; the plugin dials the broker ID and installs its relay, builds its Extension with the Factory's New and returns the settings it rejects, or none. The catalog then reads each sentence, declared against the run's types. When a step matches a plugin's sentence, the runtime invokes it; the registry sends Execute with the operation, the values, the State's snapshot, the files and their folder, the GitRef and the Workflow; the client calls the operation's full gRPC path; the plugin's relay sends each span as it ends; the response's changes, then its file changes, are applied to the State, then its Error fails the step. When the application stops, the plugin is closed." /> }}

1. **Launch.** {{ <ref id="cmp.host.registry" /> }} launches the plugins concurrently, one task each. {{ <ref id="cmp.host.launcher" /> }} starts the binary with none of Sauron's environment and shakes hands at protocol version 5.
2. **Capabilities.** {{ <ref id="cmp.host.client" /> }} reads the sentences, each with its description and example, and the settings schema in one call, which {{ <ref id="cmp.sdk.extension" /> }} answers with no settings. The client checks the schema again; one it refuses fails the launch, naming the plugin. `run`, `validate` and `vocabulary` all do this.
3. **Settings, for `validate` and `run`.** Once every plugin has launched, the registry matches every `SAURON_PLUGIN_*` variable to a setting, then, plugin by plugin in name order, checks the configured settings against the schema, lays the variables' values over them, checks the required settings and adds every sensitive value to the secret mask.
4. **Configure, for `run` only.** The registry configures each plugin in name order. The client serves a trace receiver of {{ <ref id="cmp.host.relay" /> }} and sends where it is with the settings; the plugin connects {{ <ref id="cmp.sdk.relay" /> }} to it, then builds what serves its operations from the settings.
5. **The sentences.** {{ <ref id="cmp.int.catalog" /> }} reads them once the application has started, each declared against the run's types.
6. **An operation.** When a step matches a plugin's sentence, {{ <ref id="cmp.int.runtime" /> }} calls it with the filled values. The registry sends the operation with the values, the scenario's snapshot, files and folder, and its Git reference and workflow run when recorded. The changes are applied, values then files, before the step ends; then the error, if any, fails the step.
7. **Close.** When the application stops, every launched plugin is closed.

{% <deep title="For engineers: the types of a plugin call"> %}
A plugin's `main` calls `extension.Serve` with its `extension.Factory`: `Capabilities()` and `Schema()` answer the first call, and `New` builds the `extension.Extension` from the settings when `Configure` arrives, or refuses one with an `extension.SettingError`. The handshake is `protocol.Handshake`, and the host decodes the schema with `protocol.DecodeSchema`. The trace receiver is the OTLP `TraceService`, served on a go-plugin broker ID sent in `ConfigureRequest.trace_broker_id` (0 when traces are off). Every operation takes an `OperationRequest` and returns an `OperationResponse`. An operation logs with `extension.Logger(ctx)`.
{% </deep> %}

## Components

- [CLI plugin host](@/architecture/components/plugin-host.md): the CLI's side, which launches, checks, configures, calls and closes the plugins and receives their spans and log lines.
- [Plugin SDK](@/architecture/components/plugin-sdk.md): the plugin's side, what a plugin author imports.
