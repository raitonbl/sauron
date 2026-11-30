+++
title = "Sauron plugin"
description = "A Sauron plugin in depth: a process of its own that adds sentences checking an external system, its settings and their schema, what each command does with it, and the protocol."
weight = 3
sort_by = "weight"
template = "docs.html"

[extra]
kind = "view"
audience = ["product-owner", "operator", "developer", "plugin-author", "security"]
level = "detail"
view = "c2"
diagram = "c2-sauron-plugin"
+++

A Sauron plugin is a binary built with plugin-sdk that adds sentences to Sauron's language, so a scenario can check an external system a CI workflow acted on. This page shows what a plugin relates to, then goes through its process, its sentences and settings, what each command does with it, what it sends back and the protocol. [A minimal plugin](@/use/extend/building-a-plugin.md#a-minimal-plugin) shows how to write one. How the CLI launches and configures a plugin, and how a plugin serves one call with the packages of plugin-sdk, are its two workflows, under [Workflows](#workflows).

{{ <diagram src="c2-sauron-plugin" alt="The plugin author builds the Sauron plugin with Go and plugin-sdk. Inside the Sauron boundary, the Sauron CLI starts, configures and calls the plugin over gRPC, and the plugin returns its results and sends its spans and log lines back. The CLI starts and follows workflows on the CI Workflow Engine, whose workflows act on an external system; the plugin reads, with its own client, what its sentences check on that external system." /> }}

The plugin author builds the plugin, and the operator declares it in the configuration. The Sauron CLI starts it as a child process, reads its sentences and the schema of its settings, configures it with the checked settings and calls the operation behind a step; the plugin returns each result and sends its spans and log lines back. A scenario's workflow, which the CLI starts and follows on the CI Workflow Engine, acts on the external system: that is the CI's doing, and Sauron only observes it. The plugin reads, with its own client, the side effects its sentences check. A plugin checks; it does not act.

| Element | Type | Role | Details |
|---|---|---|---|
| {{ <ref id="ctx.pluginauthor" /> }} | Person | Builds the plugin | Go and plugin-sdk; declares its sentences and the schema of its settings |
| {{ <ref id="ctr.cli" /> }} | Container | Starts, checks, configures and calls the plugin | Go. See [Sauron CLI](@/architecture/containers/sauron-cli/_index.md) |
| {{ <ref id="ctr.plugin" /> }} | Container | Carries out the steps its sentences match | Go, plugin-sdk, gRPC. A child process of the CLI |
| {{ <ref id="ctx.ciengine" /> }} | External system | Runs the workflow that acts on the external system | Started and followed by the CLI, never by the plugin |
| {{ <ref id="ctx.external" /> }} | External system | What the workflow acts on and the plugin checks | Reached by the plugin's own client, with what its settings give it |

## A process of its own

- **Declared by name.** Every plugin is declared under `plugins.<name>` in the configuration, with a `file`, absolute or relative to `<home>/plugin/`, that must exist and be executable, or every command that launches the plugins fails, naming the plugin. Plugin names and setting keys reach the plugin in lower case.
- **None of Sauron's environment.** The CLI starts the binary with none of its own environment, `OTEL_*` included. The plugin has its own network and gets neither Sauron's HTTP client nor anything under `http` or `archive`: what it needs, an address or a token, reaches it only as a setting.
- **A handshake.** The two sides agree on protocol version 1 before anything else; a host of another version is refused there.
- **Its lifetime.** The plugins launch concurrently when a command's application starts, at most one plugin per logical CPU at once in the whole process, and every launched plugin is closed when the application stops, configured or not.

## Sentences and the settings schema

A plugin declares its sentences and the schema of its settings before it gets any setting, and both are the same whatever the settings.

- **A sentence** is an expression, with a description and an example that `sauron show vocabulary` shows, and the full gRPC path of the operation that carries it out. A plugin's sentence is always listed with the keyword `Then`, and a table it takes lists no columns.
- **Its values** are checked against their types, dynamic values filled first, before the plugin is called. A sentence may name a custom type the configuration defines under `types`; one that names a type the configuration does not define fails every command that launches the plugins, naming the plugin and the sentence. The plugin receives the base value: a string, an int64, a float64 or a bool.
- **The schema** gives each setting its type (string, number, bool, list of strings, or object with its own attributes), whether it is required, whether it is sensitive, and a description. Only a string, a number or a bool may be sensitive. A schema that breaks the SDK's rules fails the launch, naming the plugin, in every command.

The rules are in [Settings schema](@/use/extend/plugin-contract.md#settings-schema) and [Describing a sentence](@/use/extend/building-a-plugin.md#describing-a-sentence).

## Settings

- **From the configuration.** `plugins.<name>.settings` holds them, and `--set plugins.<name>.settings.<key>=<value>` overrides one. Text is parsed to the declared type, whatever its source, and nothing has a default.
- **From the environment.** A string, number or bool setting may be set by `SAURON_PLUGIN_<NAME>_<PATH>`, the plugin's name and the setting's dotted path in upper case (`vault`'s `auth.token` is `SAURON_PLUGIN_VAULT_AUTH_TOKEN`). It wins over the configuration. A list is set only in the configuration.
- **Sensitive** settings come only from their variable, and their values are masked in every output. One found in the configuration is refused, and its value is masked all the same.
- **The check** reports every failure, then fails the start before any feature file is read: first each variable two settings share or that names no setting of a declared plugin, then, by plugin and path, each unknown attribute, value of another type, sensitive setting in the configuration and absent required setting. No diagnostic prints a value.

Every diagnostic is in [Configuration](@/use/configuration.md#configuration) (`plugins`).

## What each command does

| Command | Launches, reads the sentences and schema | Reads `SAURON_PLUGIN_*`, checks the settings, masks the sensitive ones | Configures | Calls operations |
|---|---|---|---|---|
| `run` | yes | yes | yes, before any scenario | for each step a plugin's sentence matches |
| `validate` | yes | yes, but a required sensitive setting may be absent | no | no |
| `sauron`, when the web app starts | yes | yes | no | no |
| each execution of the web app | yes | yes | yes, before any scenario | for each step a plugin's sentence matches |
| `show vocabulary`, `export vocabulary` | yes | no | no | no |
| `version` | no | no | no | no |

`validate` also checks each literal value of a plugin's sentence against its type. Because `run` configures every plugin before any scenario, a plugin that refuses its settings fails the run at once; because the vocabulary commands check nothing, a setting a plugin would refuse, or a stale variable, does not stop them.

## Spans and log lines back

**Spans.** When `run` records traces, configuring the plugin also hands it a channel back to Sauron. The plugin continues Sauron's trace from each call and sends each span as it ends, with no retries. Sauron ends those spans as its own: they land in the scenario's `traces.jsonl` and, with `OTEL_TRACES_EXPORTER=console`, on the error output. A plugin sends no span before it is configured, so its launch is not traced by it.

**Log lines.** A line an operation writes with the SDK's logger reaches Sauron and is written with Sauron's own lines: at `log.level`, masked, and in `run`, in the `logs.jsonl` of the scenario whose trace it carries. A line with no trace, a panic for instance, goes to the run's file once the run has started; the lines of the plugin's start-up come before the run's file opens, so only the error output has them. Once the plugin serves, Sauron discards anything else the plugin writes to its error output: only `extension.Logger` still reaches Sauron. A plugin gets no level setting: Sauron drops the lines below its own.

## The protocol

The contract is one gRPC service, `sauron.extension.v1.ExtensionService`; [The plugin contract](@/use/extend/plugin-contract.md#protocol) links the file that declares it, under Protocol. The calls come in the order Terraform reads a provider's schema before it configures it:

1. After the handshake, `Capabilities` returns the sentences and the settings schema, with no settings. Every command that needs the sentences makes this call.
2. Sauron checks the settings against the schema, with no call to the plugin.
3. Only to run scenarios, `Configure` sends the checked settings once, with where to send spans; the settings the plugin rejects come back as diagnostics, and the first plugin that refuses its settings fails the start.
4. Each operation is an RPC of the plugin's own service that the sentence names by its full path. It receives the step's values, a snapshot of the scenario's values, its files by path with their folder, and the last Git ref and workflow run when known. It returns the changes to the values, then to the files, which Sauron applies in order before the step ends, and an error, which fails the step. Until `Configure` succeeds, the operations answer `FAILED_PRECONDITION`.

An operation sees the scenario only by snapshot and path, and changes it only through its response. The protocol's versions are in [Protocol](@/use/extend/plugin-contract.md#protocol).

## Workflows

- [Hosting plugins](@/architecture/containers/sauron-cli/hosting-plugins.md): the CLI's side, which launches, checks, configures and closes the plugins and receives their spans and log lines.
- [Serving a plugin call](@/architecture/containers/sauron-plugin/serving-a-plugin-call.md): the plugin's side of one operation, with the packages of plugin-sdk a plugin author imports.
