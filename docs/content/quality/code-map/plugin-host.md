+++
title = "CLI plugin host"
description = "Code map for contributors: the CLI's side of the plugins, from the registry that launches them, checks their settings and configures them to the relay and logger that bring back their spans and log lines."
weight = 3

[extra]
kind = "view"
audience = ["developer", "plugin-author", "security"]
level = "detail"
view = "c3"
diagram = "c3-plugin-host"

[[extra.elements]]
id = "cmp.host.registry"
name = "Plugin registry"
type = "Component"
technology = "Go, fx, internal/integration/plugin"
does = "The plugins' catalog source (grpcRegistry), built from the declared plugins. Launches every plugin when the application starts, checks their settings against their schemas unless the graph exempts them, configures them in a graph that asks for it, declares their sentences, runs a plugin's sentence, and closes every plugin when the application stops."
source = "cli/README.md#plugins-internalintegrationplugin"

[[extra.elements]]
id = "cmp.host.launcher"
name = "Launcher"
type = "Component"
technology = "Go, HashiCorp go-plugin"
does = "Starts a plugin binary with none of Sauron's environment and shakes hands with protocol.Handshake. It does not configure."
source = "cli/README.md#plugins-internalintegrationplugin"

[[extra.elements]]
id = "cmp.host.client"
name = "Extension client"
type = "Component"
technology = "Go, gRPC"
does = "Sauron's side of one plugin: reads Capabilities, the sentences and the settings schema, decoding and checking the schema with protocol.DecodeSchema; sends the settings and the trace broker ID with Configure, invokes an operation with Execute through the protocol's codec, and closes the plugin."
source = "cli/README.md#plugins-internalintegrationplugin"

[[extra.elements]]
id = "cmp.host.relay"
name = "Trace relay"
type = "Component"
technology = "Go, OTLP"
does = "Serves the OTLP TraceService on a go-plugin broker ID during Configure, and ends each span a plugin sends on Sauron's own span processors, as if it had ended in Sauron."
source = "cli/README.md#plugins-internalintegrationplugin"

[[extra.elements]]
id = "cmp.host.logger"
name = "Plugin logger"
type = "Component"
technology = "Go, hclog, zap"
does = "Writes each line go-plugin parses from a plugin's stderr as one entry of Sauron's logger, named plugin.<name> or plugin.<name>.<binary>, at the line's level; a line with a trace.id is routed as any of Sauron's."
source = "cli/README.md#plugins-internalintegrationplugin"
+++

{{ <diagram src="c3-plugin-host" alt="Inside the Sauron CLI: the catalog reads the plugins' definitions from the plugin registry. The registry launches each plugin as a task of the application core's worker pool, with the launcher, reads the plugin variables from the configuration and adds each sensitive setting to its secret mask, and reads the sentences and the settings schema, configures and executes through the extension client; it declares each sentence against the runtime's types and applies a response's changes to the State. The launcher starts the plugin process and shakes hands; the client calls it over gRPC and serves the trace relay during Configure. The plugin process sends its spans to the relay and writes its log lines to stderr for the plugin logger; both hand them to telemetry." /> }}

{% <takeaways> %}
- A plugin has three stages at start: it is launched and its sentences and schema read; for `validate` and `run`, its settings are checked; for `run` only, it is configured with them.
- A plugin's sentence is a catalog definition like any other; the registry calls the plugin when a step matches it.
- What a plugin traces and logs comes back through Sauron, masked and written like Sauron's own.
{% </takeaways> %}

## Legend

Each box inside the dashed boundary is a component of {{ <ref id="ctr.cli" /> }}. {{ <ref id="cmp.int.catalog" /> }} and {{ <ref id="cmp.int.runtime" /> }} are in [CLI integration](@/quality/code-map/cli-integration.md), {{ <ref id="cmp.run.app" /> }}, {{ <ref id="cmp.run.config" /> }} and {{ <ref id="cmp.run.telemetry" /> }} in [CLI run pipeline](@/quality/code-map/cli-run-pipeline.md). An arrow reads from its tail to its head.

## Relationships

| From | To | What |
|---|---|---|
| {{ <ref id="cmp.int.catalog" /> }} | {{ <ref id="cmp.host.registry" /> }} | `Definitions(ctx, types)`: the registry is an `integration.Source` |
| {{ <ref id="cmp.host.registry" /> }} | {{ <ref id="cmp.run.app" /> }} | One task per plugin on the application's `pond.Pool`, so `execution.concurrency` bounds how many start at once |
| {{ <ref id="cmp.host.registry" /> }} | {{ <ref id="cmp.run.config" /> }} | Reads `Configuration.PluginEnvironment`, the `SAURON_PLUGIN_*` variables; `SecretMask.Add` with each sensitive value, on the graph's one `*config.SecretMask` |
| {{ <ref id="cmp.host.launcher" /> }} | {{ <ref id="ctr.plugin" /> }} | Starts the binary; handshake with `protocol.Handshake` |
| {{ <ref id="cmp.host.client" /> }} | {{ <ref id="ctr.plugin" /> }} | `Capabilities`, `Configure`, the operations, over gRPC |
| {{ <ref id="ctr.plugin" /> }} | {{ <ref id="cmp.host.relay" /> }}, {{ <ref id="cmp.host.logger" /> }} | Spans over OTLP on the broker ID; log lines on stderr |
| {{ <ref id="cmp.host.relay" /> }}, {{ <ref id="cmp.host.logger" /> }} | {{ <ref id="cmp.run.telemetry" /> }} | `telemetry.Relay`; the zap logger |

## Notes

**Three stages at start.** When the application starts, the registry ([registry.go](https://github.com/Delfimarime/sauron/blob/main/cli/internal/integration/plugin/registry.go)) runs them in order:

| Stage | What | In |
|---|---|---|
| Launch | every plugin concurrently: the launcher, then `Capabilities`, which returns the sentences and the settings schema; a schema the host refuses fails the launch, naming the plugin | `run`, `validate`, `vocabulary` |
| Settings | once all have launched, in name order: every `SAURON_PLUGIN_*` variable matched to an attribute, each plugin's settings checked against its schema, the variables' values laid over them, the required attributes checked, and every sensitive value added to the secret mask | `run`, `validate`; never `vocabulary`, whose graph has `plugin.WithoutSettings()` |
| Configure | each plugin with its resolved settings, in name order | `run`, whose graph has `plugin.WithConfigure()` |

Every launch failure is reported, and every plugin that started is stopped when any fails. Every settings failure is reported too, and fails the start before any feature file is read: first the variables' failures, each naming the variable with no plugin prefix (`start: SAURON_PLUGIN_GONE_TOKEN: names no setting of a configured plugin`), then the settings' failures by plugin name then path (`start: plugin "<name>": settings: …`); the first plugin that refuses its settings at `Configure` fails the start the same way. A diagnostic names types and paths, never a value.

**Settings from the environment.** A scalar attribute's variable is `SAURON_PLUGIN_` followed by the plugin's name and the attribute's dotted path, upper case, every other character read as `_`: attribute `auth.token` of plugin `vault` is `SAURON_PLUGIN_VAULT_AUTH_TOKEN`. The environment wins over the configuration. Two attributes of different plugins with one variable, a variable of a list, and a variable that names no attribute of a configured plugin each fail the settings stage, naming the variable and never its value. Two attributes of one plugin's schema with one variable are refused earlier: the client's `protocol.DecodeSchema` refuses that schema in the launch stage, so the plugin fails to launch in every command, `vocabulary` included. A sensitive attribute is refused in the configuration and comes only from its variable. Text, from any source, is parsed to the declared type: a number or a bool. In `validate`, a required attribute that is also sensitive may be absent, so it needs no credentials.

**A plugin's sentence.** Each definition has the keyword `Then` and the plugin's name as its source. A custom type the configuration does not define fails the start, naming the plugin and the sentence. The bind sends the plugin the operation, the filled values, the State's snapshot, its files with their folder, and the GitRef and Workflow when recorded, then applies the response's changes before the step ends.

**Nothing of Sauron's environment.** The launcher ([launcher.go](https://github.com/Delfimarime/sauron/blob/main/cli/internal/integration/plugin/launcher.go)) passes the plugin none of it, `OTEL_*` included: a `SAURON_PLUGIN_*` value reaches it only as a setting, through `Configure`. The plugin continues the trace from each call's `traceparent`. Plugins send no spans before `Configure`.

**The files.** The client is [extension_client.go](https://github.com/Delfimarime/sauron/blob/main/cli/internal/integration/plugin/extension_client.go), the relay [trace_relay.go](https://github.com/Delfimarime/sauron/blob/main/cli/internal/integration/plugin/trace_relay.go), the logger [logger.go](https://github.com/Delfimarime/sauron/blob/main/cli/internal/integration/plugin/logger.go), and the fx options [fx.go](https://github.com/Delfimarime/sauron/blob/main/cli/internal/integration/plugin/fx.go).

{% <deep title="Where this comes from"> %}
The CLI README's [Plugins](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#plugins-internalintegrationplugin) and [Telemetry](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#telemetry); the SDK README's [Protocol](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#protocol); the package [internal/integration/plugin](https://github.com/Delfimarime/sauron/tree/main/cli/internal/integration/plugin).
{% </deep> %}

## Zoom

[A plugin call](@/architecture/runtime/a-plugin-call.md) follows a plugin from its launch to a step that calls it. The plugin's side is [the plugin SDK](@/quality/code-map/plugin-sdk.md).
