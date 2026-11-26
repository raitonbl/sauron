+++
title = "CLI plugin host"
description = "The CLI's side of the plugins, from the registry that launches them, checks their settings and configures them to the relay and logger that bring back their spans and log lines."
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
details = "Go, fx. Package `internal/integration/plugin`. `grpcRegistry` is an `integration.Source`: the catalog calls its `Definitions(ctx, types)`. Each plugin's sentence has the keyword `Then` and the plugin's name as its source, and a custom type the configuration does not define fails the start, naming the plugin and the sentence. A bind sends the plugin the operation, the filled values, the State's snapshot, its files with their folder, and the GitRef and Workflow when recorded, then applies the response's changes before the step ends. The start has three stages, described after the diagram; every launch failure is reported and every plugin that started is stopped when any fails."
role = "The plugins' catalog source (grpcRegistry), built from the declared plugins. Launches every plugin when the application starts, checks their settings against their schemas unless the graph exempts them, configures them in a graph that asks for it, declares their sentences, runs a plugin's sentence, and closes every plugin when the application stops."
source = "cli/README.md#plugins-internalintegrationplugin"

[[extra.elements]]
id = "cmp.host.launcher"
name = "Launcher"
type = "Component"
details = "Go, HashiCorp go-plugin. Package `internal/integration/plugin`. It passes the plugin none of Sauron's environment, `OTEL_*` included: a `SAURON_PLUGIN_*` value reaches the plugin only as a setting, through `Configure`."
role = "Starts a plugin binary with none of Sauron's environment and shakes hands with protocol.Handshake. It does not configure."
source = "cli/README.md#plugins-internalintegrationplugin"

[[extra.elements]]
id = "cmp.host.client"
name = "Extension client"
type = "Component"
details = "Go, gRPC. Package `internal/integration/plugin`. It reads `Capabilities`, decodes the schema with `protocol.DecodeSchema` of the plugin SDK, sends `Configure` and invokes an operation through the protocol's codec."
role = "Sauron's side of one plugin: reads Capabilities, the sentences and the settings schema, decoding and checking the schema with protocol.DecodeSchema; sends the settings and the trace broker ID with Configure, invokes an operation with Execute through the protocol's codec, and closes the plugin."
source = "cli/README.md#plugins-internalintegrationplugin"

[[extra.elements]]
id = "cmp.host.relay"
name = "Trace relay"
type = "Component"
details = "Go, OTLP. Package `internal/integration/plugin`, serving the OTLP TraceService; it hands each span to the graph's `telemetry.Relay`. The plugin continues the trace from each call's `traceparent`. Plugins send no spans before `Configure`."
role = "Serves the OTLP TraceService on a go-plugin broker ID during Configure, and ends each span a plugin sends on Sauron's own span processors, as if it had ended in Sauron."
source = "cli/README.md#plugins-internalintegrationplugin"

[[extra.elements]]
id = "cmp.host.logger"
name = "Plugin logger"
type = "Component"
details = "Go, hclog, zap. Package `internal/integration/plugin`."
role = "Writes each line go-plugin parses from a plugin's stderr as one entry of Sauron's logger, named plugin.<name> or plugin.<name>.<binary>, at the line's level; a line with a trace.id is routed as any of Sauron's."
source = "cli/README.md#plugins-internalintegrationplugin"
+++

This view opens the [Sauron CLI](@/architecture/containers/sauron-cli.md) at its side of the plugins: the registry that launches them, checks their settings and configures them, and the relay and logger that bring back their spans and log lines. A plugin has three stages at start. What a plugin traces and logs comes back through Sauron, masked and written like Sauron's own. [A plugin call](@/architecture/containers/sauron-plugin.md#a-plugin-call) follows a plugin from its launch to a step that calls it, and the plugin's side is [Plugin SDK](@/architecture/components/plugin-sdk.md).

{{ <ref id="cmp.int.catalog" /> }} and {{ <ref id="cmp.int.runtime" /> }} are in [CLI integration](@/architecture/components/cli-integration.md); {{ <ref id="cmp.run.app" /> }}, {{ <ref id="cmp.run.config" /> }} and {{ <ref id="cmp.run.telemetry" /> }} are in [CLI run pipeline](@/architecture/components/cli-run-pipeline.md).

{{ <diagram src="c3-plugin-host" alt="Inside the Sauron CLI: the catalog reads the plugins' definitions from the plugin registry. The registry launches each plugin as a task of the application core's worker pool, with the launcher, reads the plugin variables from the configuration and adds each sensitive setting to its secret mask, and reads the sentences and the settings schema, configures and executes through the extension client; it declares each sentence against the runtime's types and applies a response's changes to the State. The launcher starts the plugin process and shakes hands; the client calls it over gRPC and serves the trace relay during Configure. The plugin process sends its spans to the relay and writes its log lines to stderr for the plugin logger; both hand them to telemetry." /> }}

The {{ <ref id="cmp.int.catalog" /> }} reads the plugins' definitions from the {{ <ref id="cmp.host.registry" /> }}. The registry launches each plugin as one task on the {{ <ref id="cmp.run.app" /> }}'s `pond.Pool`, so `execution.concurrency` bounds how many start at once. It reads `Configuration.PluginEnvironment`, the `SAURON_PLUGIN_*` variables, from the {{ <ref id="cmp.run.config" /> }} and adds each sensitive value with `SecretMask.Add` to the graph's one mask. The {{ <ref id="cmp.host.launcher" /> }} starts the binary of the {{ <ref id="ctr.plugin" /> }} and shakes hands with `protocol.Handshake`; the {{ <ref id="cmp.host.client" /> }} calls it over gRPC with `Capabilities`, `Configure` and the operations. The plugin sends its spans over OTLP, on the broker ID, to the {{ <ref id="cmp.host.relay" /> }}, and writes its log lines on its standard error, for the {{ <ref id="cmp.host.logger" /> }}; both hand them to {{ <ref id="cmp.run.telemetry" /> }}, the relay as a `telemetry.Relay` and the logger as the zap logger.

When the application starts, the registry runs three stages in order:

- **Launch**, in `run`, `validate` and `vocabulary`: every plugin concurrently, the launcher and then `Capabilities`, which returns the sentences and the settings schema. A schema the host refuses fails the launch, naming the plugin.
- **Settings**, in `run` and `validate`, never in `vocabulary`, whose graph has `plugin.WithoutSettings()`: once all have launched, in name order, every `SAURON_PLUGIN_*` variable is matched to an attribute, each plugin's settings are checked against its schema, the variables' values are laid over them, the required attributes are checked, and every sensitive value is added to the secret mask.
- **Configure**, in `run` only, whose graph has `plugin.WithConfigure()`: each plugin with its resolved settings, in name order.

Every settings failure is reported too, and fails the start before any feature file is read: first the variables' failures, each naming the variable with no plugin prefix (`start: SAURON_PLUGIN_GONE_TOKEN: names no setting of a configured plugin`), then the settings' failures by plugin name then path (`start: plugin "<name>": settings: …`). The first plugin that refuses its settings at `Configure` fails the start the same way. A diagnostic names types and paths, never a value.

A scalar attribute's variable is `SAURON_PLUGIN_` followed by the plugin's name and the attribute's dotted path, upper case, every other character read as `_`: attribute `auth.token` of plugin `vault` is `SAURON_PLUGIN_VAULT_AUTH_TOKEN`. The environment wins over the configuration. Two attributes of different plugins with one variable, a variable of a list, and a variable that names no attribute of a configured plugin each fail the settings stage, naming the variable and never its value. Two attributes of one plugin's schema with one variable are refused earlier: the client's `protocol.DecodeSchema` refuses that schema in the launch stage, so the plugin fails to launch in every command, `vocabulary` included. A sensitive attribute is refused in the configuration and comes only from its variable. Text, from any source, is parsed to the declared type: a number or a bool. In `validate`, a required attribute that is also sensitive may be absent, so it needs no credentials.
