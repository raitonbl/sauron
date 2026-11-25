+++
title = "Plugin SDK"
description = "The packages of plugin-sdk inside a plugin process: what a plugin's main and operations use, how a sentence is written, the protocol Sauron and a plugin agree on, and the SDK's own parts."
weight = 4

[extra]
kind = "view"
audience = ["developer", "plugin-author"]
level = "detail"
view = "c3"
diagram = "c3-plugin-sdk"

[[extra.elements]]
id = "cmp.sdk.extension"
name = "extension"
type = "Component"
technology = "Go, plugin-sdk/extension"
does = "What a plugin's main and its operations use: Serve with the plugin's Factory and one WithService per service, the Factory's Capabilities and New, the Extension and its operations, Request and Response, Logger, HTTPClient and SettingError."
source = "plugin-sdk/README.md#packages"

[[extra.elements]]
id = "cmp.sdk.step"
name = "step"
type = "Component"
technology = "Go, plugin-sdk/step"
does = "What a step works with: the value types (Table, DocString, Glob, Date, Size), Convert, and the run so far: GitRef, Workflow, MergeRequest, the Values and Files interfaces."
source = "plugin-sdk/README.md#packages"

[[extra.elements]]
id = "cmp.sdk.expression"
name = "step/expression"
type = "Component"
technology = "Go, plugin-sdk/step/expression"
does = "How a sentence is written: Parse and MustParse, Expression with its words, parameters and block, the parameter types and the Go type each delivers, quoting, custom placeholders (CheckCustomName) and Accepts."
source = "plugin-sdk/README.md#packages"

[[extra.elements]]
id = "cmp.sdk.protocol"
name = "protocol"
type = "Component"
technology = "Go, gRPC, go-plugin, plugin-sdk/protocol"
does = "What Sauron and a plugin agree on: Handshake at protocol version 4, Kind, Propagator, the generated extensionpb, and the host's half of the codec (EncodeRequest, DecodeResponse)."
source = "plugin-sdk/README.md#protocol"

[[extra.elements]]
id = "cmp.sdk.api"
name = "Wire spec"
type = "Component"
technology = "Protocol Buffers, buf"
does = "The protobuf contract, one buf module laid out by package under api/sauron/extension/v1. The gRPC code is generated where its go_package says, protocol/extensionpb."
source = "plugin-sdk/README.md#protocol"

[[extra.elements]]
id = "cmp.sdk.wire"
name = "internal/wire"
type = "Component"
technology = "Go, plugin-sdk/internal/wire"
does = "The model of an operation call (Request, Response, Values, Files, changes) and the full codec, which extension and protocol both serve; each mapping is round-trip tested there."
source = "plugin-sdk/README.md#packages"

[[extra.elements]]
id = "cmp.sdk.relay"
name = "internal/relay"
type = "Component"
technology = "Go, OTLP, plugin-sdk/internal/relay"
does = "The plugin side of the trace relay. Configure dials the broker ID Sauron sent and installs it; its exporter sends each span as it ends, with no retries."
source = "plugin-sdk/README.md#protocol"

[[extra.elements]]
id = "cmp.sdk.watch"
name = "pkg/watch"
type = "Component"
technology = "Go, plugin-sdk/pkg/watch"
does = "A general-purpose library with no Sauron concept in it: Until polls a probe until it returns a value, fails or the ctx deadline passes; Await, Check and NotYet build on it."
source = "plugin-sdk/README.md#packages"
+++

{{ <diagram src="c3-plugin-sdk" alt="Inside a plugin process: the plugin author writes the plugin's main and operations with extension. extension declares sentences and checks operations with step/expression, converts values with step, serves with the handshake of protocol, decodes requests and encodes responses with internal/wire and installs internal/relay during Configure. protocol holds the host's half of the codec of internal/wire and the code generated from the wire spec. In the sauron CLI, the extension client calls extension over gRPC and encodes requests with protocol; internal/relay sends each span to the CLI's trace relay; the CLI's runtime compiles sentences from the words of step/expression, and its service building blocks wait with pkg/watch." /> }}

{% <takeaways> %}
- A plugin author imports `extension`; it serves the plugin and holds the operations' one signature.
- `protocol` is the contract both sides share, and `step/expression` the one lexer both read sentences with.
- The SDK's internals, `internal/wire` and `internal/relay`, are not for plugin authors.
{% </takeaways> %}

## Legend

The boxes in the "Plugin process" boundary are packages of [plugin-sdk](https://github.com/Delfimarime/sauron/tree/main/plugin-sdk) as a plugin binary, {{ <ref id="ctr.plugin" /> }}, holds them. The boxes in the "sauron CLI" boundary are the CLI components that meet them, from [CLI plugin host](@/architecture/components/plugin-host.md) and [CLI integration](@/architecture/components/cli-integration.md). An arrow reads from its tail to its head.

## Relationships

| From | To | What |
|---|---|---|
| {{ <ref id="ctx.pluginauthor" /> }} | {{ <ref id="cmp.sdk.extension" /> }} | A plugin's `main` calls `extension.Serve` with its `Factory` and one `WithService` per service |
| {{ <ref id="cmp.sdk.extension" /> }} | {{ <ref id="cmp.sdk.expression" /> }} | A `Capability` declares its sentence with `expression.MustParse`; `Serve` refuses an operation whose parameters fail `expression.Accepts` |
| {{ <ref id="cmp.sdk.extension" /> }} | {{ <ref id="cmp.sdk.step" /> }} | `step.Convert` for an operation's parameters; the step types re-exported |
| {{ <ref id="cmp.sdk.protocol" /> }} | {{ <ref id="cmp.sdk.api" /> }} | `protocol/extensionpb`, generated by `make plugin-sdk/proto` |
| {{ <ref id="cmp.host.client" /> }} | {{ <ref id="cmp.sdk.extension" /> }} | `Capabilities`, `Configure` and each operation's full gRPC path |
| {{ <ref id="cmp.sdk.relay" /> }} | {{ <ref id="cmp.host.relay" /> }} | Each span as it ends, over OTLP |
| {{ <ref id="cmp.int.runtime" /> }} | {{ <ref id="cmp.sdk.expression" /> }} | The CLI builds its regular expressions from the `Words` |
| {{ <ref id="cmp.int.lifecycle" /> }} | {{ <ref id="cmp.sdk.watch" /> }} | `expect` waits with `watch.Await` |

## Notes

**Sentences before settings.** The sentences are the `Factory`'s `Capabilities`: static, the same whatever the settings, so Sauron reads them before it sends any. `Configure` calls the `Factory`'s `New` with the settings, and the operations answer `FailedPrecondition` until it has succeeded.

**One signature per operation.** Every operation is an `extension.Operation`: a `Request` in, a `Response` out. `WithService` serves a Go type's operation methods by reflection, with the sentence's values as parameters after the `Request`. An operation changes Sauron's values and files only through its changes, which travel back in order.

**A version at the handshake.** A host of another protocol version is refused at the handshake. Version 4 renamed the proto package to `sauron.extension.v1`, which changes every gRPC method path.

**The CLI imports the SDK too.** Besides calling plugins with `protocol`, the CLI reads sentences with `step/expression`, and its expectations and toolkit wait with `pkg/watch`.

{% <deep title="Where this comes from"> %}
The SDK README's [Packages](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#packages), [A minimal plugin](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#a-minimal-plugin) and [Protocol](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#protocol); the packages [extension](https://github.com/Delfimarime/sauron/tree/main/plugin-sdk/extension), [step](https://github.com/Delfimarime/sauron/tree/main/plugin-sdk/step), [protocol](https://github.com/Delfimarime/sauron/tree/main/plugin-sdk/protocol) and [pkg/watch](https://github.com/Delfimarime/sauron/tree/main/plugin-sdk/pkg/watch), and the contract [extension.proto](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/api/sauron/extension/v1/extension.proto).
{% </deep> %}

## Zoom

[A plugin call](@/architecture/runtime/a-plugin-call.md) shows these packages answering the CLI, from the handshake to an operation.
