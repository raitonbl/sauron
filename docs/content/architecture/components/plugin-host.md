+++
title = "CLI plugin host"
description = "The CLI's side of the plugins: the registry that launches and configures them, the launcher, the client of each plugin, and the relay and logger that bring back its spans and log lines."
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
does = "The plugins' catalog source (grpcRegistry), built from the declared plugins. Launches every plugin when the application starts, configures them in a graph that asks for it, declares their sentences, runs a plugin's sentence, and closes every plugin when the application stops."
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
does = "Sauron's side of one plugin: reads Capabilities, sends the settings and the trace broker ID with Configure, invokes an operation with Execute through the protocol's codec, and closes the plugin."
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

{{ <diagram src="c3-plugin-host" alt="Inside the sauron CLI: the catalog reads the plugins' definitions from the plugin registry. The registry launches each plugin as a task of the application core's worker pool, with the launcher, and reads capabilities, configures and executes through the extension client; it declares each sentence against the runtime's types and applies a response's changes to the State. The launcher starts the plugin process and shakes hands; the client calls it over gRPC and serves the trace relay during Configure. The plugin process sends its spans to the relay and writes its log lines to stderr for the plugin logger; both hand them to telemetry." /> }}

{% <takeaways> %}
- A plugin has two stages: it is launched and its sentences read, then, for `run` only, configured with its settings.
- A plugin's sentence is a catalog definition like any other; the registry calls the plugin when a step matches it.
- What a plugin traces and logs comes back through Sauron, masked and written like Sauron's own.
{% </takeaways> %}

## Legend

Each box inside the dashed boundary is a component of {{ <ref id="ctr.cli" /> }}. {{ <ref id="cmp.int.catalog" /> }} and {{ <ref id="cmp.int.runtime" /> }} are in [CLI integration](@/architecture/components/cli-integration.md), {{ <ref id="cmp.run.app" /> }} and {{ <ref id="cmp.run.telemetry" /> }} in [CLI run pipeline](@/architecture/components/cli-run-pipeline.md). An arrow reads from its tail to its head.

## Relationships

| From | To | What |
|---|---|---|
| {{ <ref id="cmp.int.catalog" /> }} | {{ <ref id="cmp.host.registry" /> }} | `Definitions(ctx, types)`: the registry is an `integration.Source` |
| {{ <ref id="cmp.host.registry" /> }} | {{ <ref id="cmp.run.app" /> }} | One task per plugin on the application's `pond.Pool`, so `execution.concurrency` bounds how many start at once |
| {{ <ref id="cmp.host.launcher" /> }} | {{ <ref id="ctr.plugin" /> }} | Starts the binary; handshake with `protocol.Handshake` |
| {{ <ref id="cmp.host.client" /> }} | {{ <ref id="ctr.plugin" /> }} | `Capabilities`, `Configure`, the operations, over gRPC |
| {{ <ref id="ctr.plugin" /> }} | {{ <ref id="cmp.host.relay" /> }}, {{ <ref id="cmp.host.logger" /> }} | Spans over OTLP on the broker ID; log lines on stderr |
| {{ <ref id="cmp.host.relay" /> }}, {{ <ref id="cmp.host.logger" /> }} | {{ <ref id="cmp.run.telemetry" /> }} | `telemetry.Relay`; the zap logger |

## Notes

**Launch, then configure.** When the application starts, the registry ([registry.go](https://github.com/Delfimarime/sauron/blob/main/cli/internal/integration/plugin/registry.go)) launches every plugin concurrently, then reads its capabilities. Only in a graph with `plugin.WithConfigure()`, which is `run`'s, it then configures each launched plugin with its own `settings`, in name order. Every launch failure is reported, and every plugin that started is stopped when any fails; the first plugin that refuses its settings fails the start the same way.

**A plugin's sentence.** Each definition has the keyword `Then` and the plugin's name as its source. A custom type the configuration does not define fails the start, naming the plugin and the sentence. The bind sends the plugin the operation, the filled values, the State's snapshot, its files with their folder, and the GitRef and Workflow when recorded, then applies the response's changes before the step ends.

**Nothing of Sauron's environment.** The launcher ([launcher.go](https://github.com/Delfimarime/sauron/blob/main/cli/internal/integration/plugin/launcher.go)) passes the plugin none of it, `OTEL_*` included; the plugin continues the trace from each call's `traceparent`. Plugins send no spans before `Configure`.

**The files.** The client is [extension_client.go](https://github.com/Delfimarime/sauron/blob/main/cli/internal/integration/plugin/extension_client.go), the relay [trace_relay.go](https://github.com/Delfimarime/sauron/blob/main/cli/internal/integration/plugin/trace_relay.go), the logger [logger.go](https://github.com/Delfimarime/sauron/blob/main/cli/internal/integration/plugin/logger.go), and the fx options [fx.go](https://github.com/Delfimarime/sauron/blob/main/cli/internal/integration/plugin/fx.go).

{% <deep title="Where this comes from"> %}
The CLI README's [Plugins](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#plugins-internalintegrationplugin) and [Telemetry](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#telemetry); the SDK README's [Protocol](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#protocol); the package [internal/integration/plugin](https://github.com/Delfimarime/sauron/tree/main/cli/internal/integration/plugin).
{% </deep> %}

## Zoom

[A plugin call](@/architecture/runtime/a-plugin-call.md) follows a plugin from its launch to a step that calls it. The plugin's side is [the plugin SDK](@/architecture/components/plugin-sdk.md).
