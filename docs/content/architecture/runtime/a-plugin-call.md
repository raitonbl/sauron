+++
title = "A plugin call"
description = "A plugin from its launch to a step that calls it: the handshake, the sentences and schema read, the settings checked, Configure with the trace relay, then one operation and its changes."
weight = 3

[extra]
kind = "view"
audience = ["developer", "plugin-author", "security"]
level = "detail"
view = "sequence"
diagram = "seq-plugin-call"
+++

{{ <diagram src="seq-plugin-call" alt="A sequence over time between the Sauron CLI and a Sauron plugin, in three stages at start. Launch: the plugin registry launches the plugin as a task of the pool; the launcher starts the binary with none of Sauron's environment and shakes hands over go-plugin at protocol version 5. The registry asks the extension client for the capabilities, which the plugin's extension answers from its Factory with no settings: the sentences and the settings schema; a schema the host refuses fails the launch. Settings, for validate and run, once every plugin launched: the registry matches every SAURON_PLUGIN_* variable to an attribute, checks each plugin's settings against its schema, lays the variables' values over them, checks the required attributes and adds every sensitive value to the secret mask. Configure, for run only: the registry configures the plugin with its resolved settings; the client serves the OTLP trace service on a broker ID and sends Configure with the settings and that ID; the plugin dials the broker ID and installs its relay, builds its Extension with the Factory's New and returns the settings it rejects, or none. The catalog then reads each sentence, declared against the run's types. When a step matches a plugin's sentence, the runtime invokes it; the registry sends Execute with the operation, the values, the State's snapshot, the files and their folder, the GitRef and the Workflow; the client calls the operation's full gRPC path; the plugin's relay sends each span as it ends; the response's changes, then its file changes, are applied to the State, then its Error fails the step. When the application stops, the plugin is closed." /> }}

{% <takeaways> %}
- The sentences and the settings schema are read before any setting is sent, by every command that needs them; `validate` and `run` check the settings, only `run` sends them.
- An operation sees the scenario's values and files by snapshot and path, and changes them only through its response.
- The plugin's spans go back to Sauron, which writes them with its own.
{% </takeaways> %}

## What happens

1. **Launch.** When the application starts, {{ <ref id="cmp.host.registry" /> }} launches the plugins concurrently, one task of the application's pool each. {{ <ref id="cmp.host.launcher" /> }} starts the binary with none of Sauron's environment and shakes hands with `protocol.Handshake`, at protocol version 5; a host of another version is refused there.
2. **Capabilities.** {{ <ref id="cmp.host.client" /> }} reads the plugin's sentences, each with its description and example, and the schema of its settings, in one call. {{ <ref id="cmp.sdk.extension" /> }} answers from the `Factory`, with no settings. The client decodes the schema and checks it again; a schema it refuses fails the launch, naming the plugin. `run`, `validate` and `vocabulary` all do this.
3. **Settings, for `validate` and `run`.** Once every plugin has launched, the registry matches every `SAURON_PLUGIN_*` variable to an attribute of a configured plugin, then, plugin by plugin in name order, checks the configuration's settings against the schema, lays the variables' values over them, parsed to the declared type, checks the required attributes, and adds every sensitive value to the secret mask. Every failure is reported and fails the start: first each variable two attributes share or that names no attribute, naming the variable, then each settings failure, naming the plugin and the attribute's path. `vocabulary` skips this stage: it resolves no variable and checks nothing.
4. **Configure, for `run` only.** The registry configures each plugin, in name order, with its resolved settings. The client serves the OTLP `TraceService` of {{ <ref id="cmp.host.relay" /> }} on a go-plugin broker ID and sends it with the settings. The plugin dials that ID and installs {{ <ref id="cmp.sdk.relay" /> }}, then builds its `Extension` with the `Factory`'s `New`. Settings it rejects come back as diagnostics, and the first plugin that refuses its settings fails the start.
5. **The sentences.** {{ <ref id="cmp.int.catalog" /> }} reads the registry once the application has started. Each sentence is declared against the run's types; a custom type the configuration does not define fails the start, naming the plugin and the sentence.
6. **An operation.** When a step matches a plugin's sentence, {{ <ref id="cmp.int.runtime" /> }} calls its bind with the filled values. The registry sends `Execute` with the operation, the values, the State's snapshot, the scenario's files by path with their folder, and the `GitRef` and `Workflow` when recorded. The plugin serves the operation at its full gRPC path. The response's changes are applied to the State in order, then its file changes, before the step ends; then its `Error` fails the step.
7. **Close.** When the application stops, every launched plugin is closed, configured or not.

## Notes

**Traces.** The plugin continues Sauron's trace from each call's `traceparent` and sends each span as it ends, with no retries. Sauron ends it on its own span processors: it lands in the scenario's `traces.jsonl` and, when `OTEL_TRACES_EXPORTER` is `console`, on the error output with Sauron's spans. A plugin sends no spans before `Configure`, so its launch is not traced by it.

**Logs.** A line the plugin writes with `extension.Logger` reaches Sauron's logger through go-plugin and lands in the `logs.jsonl` of the scenario whose `trace.id` it carries.

**Before Configure,** the plugin's operations answer `FailedPrecondition`.

{% <deep title="Where this comes from"> %}
The CLI README's [Plugins](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#plugins-internalintegrationplugin) and [Telemetry](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#telemetry); the SDK README's [Protocol](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#protocol) and [A minimal plugin](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#a-minimal-plugin); the files [registry.go](https://github.com/Delfimarime/sauron/blob/main/cli/internal/integration/plugin/registry.go), [extension_client.go](https://github.com/Delfimarime/sauron/blob/main/cli/internal/integration/plugin/extension_client.go) and [server.go](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/extension/server.go).
{% </deep> %}
