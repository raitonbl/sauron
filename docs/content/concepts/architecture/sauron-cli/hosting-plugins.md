+++
title = "Hosting plugins"
description = "When a command starts, the CLI launches every declared plugin, reads its sentences and the schema of its settings, checks the settings, configures the plugin for a run, and closes it when the command ends."
weight = 30

[extra]
kind = "view"
audience = ["developer", "plugin-author", "security"]
view = "c3"
diagram = "c3-plugin-host"

[[extra.elements]]
id = "cmp.host.registry"
name = "Plugin registry"
type = "Component"
details = "Go. Package `internal/integration/plugin`. `grpcRegistry` is a `sentenceSource` of the catalog (`integration.AsSentenceSource`): the catalog calls its `Definitions(ctx, types)`. Each plugin's sentence has the keyword `Then` and the plugin's name as its source, and a custom type no configuration defines is kept for the project to resolve, and fails only the validation or run of a project that lacks it, naming the plugin and the sentence. A bind sends the plugin the operation, the filled values, the State's snapshot, its files with their folder, and the Git ref and workflow run when recorded, then applies the response's changes before the step ends. The start has three stages, described under the sequence; every launch failure is reported and every plugin that started is stopped when any fails."
role = "The plugins' catalog source (grpcRegistry), built from the declared plugins. Launches every plugin when the application starts, checks their settings against their schemas unless the graph exempts them, configures them in a graph that asks for it, declares their sentences, runs a plugin's sentence, and closes every plugin when the application stops."

[[extra.elements]]
id = "cmp.host.launcher"
name = "Launcher"
type = "Component"
details = "Go. Package `internal/integration/plugin`. It passes the plugin none of Sauron's environment, `OTEL_*` included: a `SAURON_PLUGIN_*` value reaches the plugin only as a setting, through `Configure`."
role = "Starts a plugin binary with none of Sauron's environment and shakes hands with protocol.Handshake. It does not configure."

[[extra.elements]]
id = "cmp.host.client"
name = "Extension client"
type = "Component"
details = "Go, gRPC. Package `internal/integration/plugin`. It reads `Capabilities`, decodes the schema with `protocol.DecodeSchema` of the plugin SDK, sends `Configure` and invokes an operation through the protocol's codec."
role = "Sauron's side of one plugin: reads Capabilities, the sentences and the settings schema, decoding and checking the schema with protocol.DecodeSchema; sends the settings and the trace broker ID with Configure, invokes an operation with Execute through the protocol's codec, and closes the plugin."

[[extra.elements]]
id = "cmp.host.relay"
name = "Trace relay"
type = "Component"
details = "Go, OTLP. Package `internal/integration/plugin`, serving the OTLP TraceService; it hands each span to the graph's `telemetry.Relay`. The plugin continues the trace from each call's `traceparent`. Plugins send no spans before `Configure`."
role = "Serves the OTLP TraceService on a broker ID during Configure, and ends each span a plugin sends on Sauron's own span processors, as if it had ended in Sauron."

[[extra.elements]]
id = "cmp.host.logger"
name = "Plugin logger"
type = "Component"
details = "Go. Package `internal/integration/plugin`."
role = "Writes each line of a plugin's stderr as one entry of Sauron's logger, named plugin.<name> or plugin.<name>.<binary>, at the line's level; a line with a trace.id is routed as any of Sauron's."
+++

Hosting plugins starts when a command's application starts and ends when it stops. It is the [Sauron CLI](@/concepts/architecture/sauron-cli/_index.md)'s side of the plugins: the registry that launches them, checks their settings and configures them, and the relay and logger that bring back their spans and log lines. A plugin has three stages at start. What a plugin traces and logs comes back through Sauron, masked and written like Sauron's own. The plugin's side of one call is [Serving a plugin call](@/concepts/architecture/sauron-plugin/serving-a-plugin-call.md), and the plugin itself is described on [Sauron plugin](@/concepts/architecture/sauron-plugin/_index.md).

{{ <ref id="cmp.int.catalog" /> }} and {{ <ref id="cmp.int.runtime" /> }} are in [Executing a step](@/concepts/architecture/sauron-cli/executing-a-step.md), which calls a plugin's sentence; {{ <ref id="cmp.run.app" /> }}, {{ <ref id="cmp.run.config" /> }} and {{ <ref id="cmp.run.telemetry" /> }} are in [Running a project](@/concepts/architecture/sauron-cli/running-a-collection.md).

{{ <diagram src="c3-plugin-host" alt="Inside the Sauron CLI: the catalog reads the plugins' definitions from the plugin registry. The registry launches each plugin as a task of the process's plugin-start bound, with the launcher, reads the plugin variables from the configuration and adds each sensitive setting to its secret mask, and reads the sentences and the settings schema, configures and executes through the extension client; it declares each sentence against the runtime's types and applies a response's changes to the State. The launcher starts the plugin process and shakes hands, dials it with telemetry's gRPC client handler and hands the client telemetry's relay, and hands the plugin's stderr to the plugin logger, named for the plugin; the client calls the plugin over gRPC and serves the trace relay during Configure. The plugin process sends its spans to the relay and writes its log lines to stderr for the plugin logger; both hand them to telemetry, and the logger masks a line's numbers with the configuration's secret mask." /> }}

The {{ <ref id="cmp.int.catalog" /> }} reads the plugins' definitions from the {{ <ref id="cmp.host.registry" /> }}. The registry launches each plugin as one task on the {{ <ref id="cmp.run.app" /> }}'s pool, in its part for plugin starts, so at most one plugin per CPU starts at once in the whole process: the executions of the web server share that limit, and one may wait for another's plugins to start. It reads `Configuration.PluginEnvironment`, the `SAURON_PLUGIN_*` variables, from the {{ <ref id="cmp.run.config" /> }} and adds each sensitive value with `SecretMask.Add` to the graph's one mask. The {{ <ref id="cmp.host.launcher" /> }} starts the binary of the {{ <ref id="ctr.plugin" /> }} and shakes hands with `protocol.Handshake`; the {{ <ref id="cmp.host.client" /> }} calls it over gRPC with `Capabilities`, `Configure` and the operations. The launcher gives that connection telemetry's `GRPCClientHandler`, built on its tracer provider, which records a span for each call to the plugin and carries the call's `traceparent` with `protocol.Propagator`; it hands the client the graph's `telemetry.Relay`, and it hands the plugin's standard error to the plugin logger, named for the plugin. The plugin sends its spans over OTLP, on the broker ID, to the {{ <ref id="cmp.host.relay" /> }}, and writes its log lines on its standard error, for the {{ <ref id="cmp.host.logger" /> }}; both hand them to {{ <ref id="cmp.run.telemetry" /> }}, the relay as a `telemetry.Relay` and the logger as Sauron's logger. The logger masks the numbers of a line with the graph's `SecretMask` of the {{ <ref id="cmp.run.config" /> }}.

## The sequence

{{ <diagram src="seq-plugin-start" alt="A sequence over time between the Sauron CLI's plugin components and a Sauron plugin. When the application starts, in run, validate, the vocabulary commands and the web app, the plugin registry launches every plugin, one task of the process's plugin-start bound each: the launcher starts the binary with none of Sauron's environment, shakes hands at protocol version 1 and returns the plugin's extension client; the client asks the plugin for its capabilities, with no settings, receives the sentences and the settings schema, decodes and checks the schema and parses each sentence, and returns them to the registry, or why the launch fails. In validate, run and the web app, once every plugin launched, the registry matches every SAURON_PLUGIN_* variable to a setting, checks each plugin's settings against its schema in name order, lays the variables' values over them, checks the required settings and adds every sensitive value to the secret mask. In run and in each execution of the web app, the registry configures every plugin in name order: when Sauron records traces, the client serves the OTLP TraceService of the trace relay on a new broker ID; it sends Configure with the settings and the broker ID, 0 when traces are off; when the ID is not 0 the plugin dials it to send its spans; the plugin builds what serves its operations from the settings and returns the settings it rejects, or none. The first plugin that refuses its settings ends the loop, and the plugins after it are not configured. If a stage fails, every plugin that started is closed and the start fails. If every stage succeeds, the catalog's start reads the definitions right after the registry's: a sentence whose type the configuration does not define or cannot capture fails the start, naming the plugin and the sentence; otherwise each sentence is declared against the run's types with the keyword Then and the plugin's name as its source, and a sentence two sources declare fails the start. When the application stops, or its start fails after the registry's, every launched plugin is closed and its process stopped." /> }}

1. **Launch.** {{ <ref id="cmp.host.registry" /> }} launches the plugins concurrently, one task each. {{ <ref id="cmp.host.launcher" /> }} starts the binary with none of Sauron's environment and shakes hands at protocol version 1. `run`, `validate`, the vocabulary commands and the web app all do this.
2. **Capabilities.** {{ <ref id="cmp.host.client" /> }} reads the sentences, each with its description and example, and the settings schema in one call, which {{ <ref id="cmp.sdk.extension" /> }} answers with no settings. The client checks the schema again; one it refuses fails the launch, naming the plugin.
3. **Settings, for `validate`, `run` and the web app.** Once every plugin has launched, the registry matches every `SAURON_PLUGIN_*` variable to a setting, then, plugin by plugin in name order, checks the configured settings against the schema, lays the variables' values over them, checks the required settings and adds every sensitive value to the secret mask.
4. **Configure, for `run` and each execution of the web app.** The registry configures each plugin in name order. When Sauron records traces, the client serves a trace receiver of {{ <ref id="cmp.host.relay" /> }} and sends where it is with the settings; the plugin connects to it, then builds what serves its operations from the settings. The first plugin that refuses its settings fails the start, and the plugins after it are not configured.
5. **A stage fails.** Every plugin that started is closed, and the start fails with every launch failure, in name order, or every settings failure, or the one refused `Configure`.
6. **The sentences.** {{ <ref id="cmp.int.catalog" /> }} reads them right after the registry's start, while the application is still starting, each declared against the run's types. This is a fourth way for the start to fail: a sentence whose type cannot be captured fails it, while a custom type no configuration defines waits for a project's index to define it, naming the plugin and the sentence, and so does a sentence that two sources declare, naming both. The application's start is then undone, which closes every plugin.
7. **Close.** When the application stops, every launched plugin is closed, configured or not.

{% <devlab.details summary="For engineers: the types of the start"> %}
The vocabulary commands' graph launches the plugins with `plugin.WithoutSettings()`, which skips the settings stage and so the Configure stage; the graph of `run` and of each web-app execution launches them with `plugin.WithConfigure()`, which adds the Configure stage. The handshake is `protocol.Handshake`; the client decodes the schema with `protocol.DecodeSchema` and each sentence with `expression.Parse`. The trace receiver is the OTLP `TraceService`, served on a broker ID sent in `ConfigureRequest.trace_broker_id` (0 when traces are off).
{% </devlab.details> %}

## Settings and their variables

Every settings failure is reported, and fails the start before any feature file is read: first the variables' failures, each naming the variable with no plugin prefix (`start: SAURON_PLUGIN_GONE_TOKEN: names no setting of a configured plugin`), then the settings' failures by plugin name then path (`start: plugin "<name>": settings: …`). A diagnostic names types and paths, never a value.

A scalar attribute's variable is `SAURON_PLUGIN_` followed by the plugin's name and the attribute's dotted path, upper case, every other character read as `_`: attribute `auth.token` of plugin `vault` is `SAURON_PLUGIN_VAULT_AUTH_TOKEN`. The environment wins over the configuration. Two attributes of different plugins with one variable, a variable of a list, and a variable that names no attribute of a configured plugin each fail the settings stage, naming the variable and never its value. Two attributes of one plugin's schema with one variable are refused earlier: the client's `protocol.DecodeSchema` refuses that schema in the launch stage, so the plugin fails to launch in every command, the vocabulary commands included. A sensitive attribute is refused in the configuration and comes only from its variable. Text, from any source, is parsed to the declared type: a number or a bool. In `validate`, a required attribute that is also sensitive may be absent, so it needs no credentials.

## Decisions this workflow follows {#decisions}

Each decision below shapes a step of the sequence above, named after its link.

- {{ <ref id="ADR-0004" /> }}: **Launch** starts each plugin as a separate binary, which the client then calls over gRPC.
- {{ <ref id="ADR-0015" /> }}: **Launch** gives the binary none of Sauron's environment, and **Configure** brings its spans back through the relay. Its log lines reach Sauron's logger from its stderr, apart from those of its start-up, which reach only the error output.
- {{ <ref id="ADR-0005" /> }}: **Capabilities** reads the sentences and the settings schema with no settings, before **Settings** checks them and **Configure**, for `run` and each execution of the web app, sends them.
- {{ <ref id="ADR-0014" /> }}: **Settings** adds every sensitive value to the command's one secret mask.
- {{ <ref id="ADR-0019" /> }}: **The sentences** are declared against the run's types, and a custom type no configuration defines is resolved per project.
