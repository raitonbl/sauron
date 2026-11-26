+++
title = "Plugin SDK"
description = "The packages of plugin-sdk inside a plugin, from what its main and operations use to how a sentence is written and the protocol Sauron and a plugin agree on."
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
details = "Go. Package `plugin-sdk/extension`. Every operation is an `extension.Operation`: a `Request` in, a `Response` out; `WithService` serves a Go type's operation methods by reflection, with the sentence's values as parameters after the `Request`. An operation changes Sauron's values and files only through its changes, which travel back in order. The sentences are the `Factory`'s `Capabilities` and the settings schema its `Schema`: both static, the same whatever the settings, so Sauron reads them, in one `Capabilities` call, before it sends any; an empty schema takes no settings. `Configure` calls the `Factory`'s `New` with the settings, and the operations answer `FailedPrecondition` until it has succeeded."
role = "What a plugin's main and its operations use: Serve with the plugin's Factory and one WithService per service, the Factory's Capabilities, Schema and New, the settings schema's types (Schema, Attribute and the Type constants), the Extension and its operations, Request and Response, Logger, HTTPClient and SettingError."
source = "plugin-sdk/README.md#packages"

[[extra.elements]]
id = "cmp.sdk.step"
name = "step"
type = "Component"
details = "Go. Package `plugin-sdk/step`."
role = "What a step works with: the value types (Table, DocString, Glob, Date, Size), Convert, and the run so far: GitRef, Workflow, MergeRequest, the Values and Files interfaces."
source = "plugin-sdk/README.md#packages"

[[extra.elements]]
id = "cmp.sdk.expression"
name = "step/expression"
type = "Component"
details = "Go. Package `plugin-sdk/step/expression`, the one lexer both sides read sentences with."
role = "How a sentence is written: Parse and MustParse, Expression with its words, parameters and block, the parameter types and the Go type each delivers, quoting, custom placeholders (CheckCustomName) and Accepts."
source = "plugin-sdk/README.md#packages"

[[extra.elements]]
id = "cmp.sdk.protocol"
name = "protocol"
type = "Component"
details = "Go, gRPC, go-plugin. Package `plugin-sdk/protocol`. A host of another protocol version is refused at the handshake. Version 5 carries the settings schema in the `Capabilities` response; version 4 renamed the proto package to `sauron.extension.v1`, which changes every gRPC method path."
role = "What Sauron and a plugin agree on: Handshake at protocol version 5, Kind, Propagator, the generated extensionpb, and the host's half of the codec (EncodeRequest, DecodeResponse, DecodeSchema)."
source = "plugin-sdk/README.md#protocol"

[[extra.elements]]
id = "cmp.sdk.api"
name = "Wire spec"
type = "Component"
details = "Protocol Buffers, buf. Module `plugin-sdk/api`. `make plugin-sdk/proto` generates `protocol/extensionpb`."
role = "The protobuf contract, one buf module laid out by package under api/sauron/extension/v1. The gRPC code is generated where its go_package says, protocol/extensionpb."
source = "plugin-sdk/README.md#protocol"

[[extra.elements]]
id = "cmp.sdk.wire"
name = "internal/wire"
type = "Component"
details = "Go. Package `plugin-sdk/internal/wire`, not for plugin authors. `CheckSchema` is the schema's check."
role = "The model of an operation call (Request, Response, Values, Files, changes) and of a settings schema, the full codec and the schema's checks (CheckSchema), which extension and protocol both serve; each mapping is round-trip tested there."
source = "plugin-sdk/README.md#packages"

[[extra.elements]]
id = "cmp.sdk.relay"
name = "internal/relay"
type = "Component"
details = "Go, OTLP. Package `plugin-sdk/internal/relay`, not for plugin authors."
role = "The plugin side of the trace relay. Configure dials the broker ID Sauron sent and installs it; its exporter sends each span as it ends, with no retries."
source = "plugin-sdk/README.md#protocol"

[[extra.elements]]
id = "cmp.sdk.watch"
name = "pkg/watch"
type = "Component"
details = "Go. Package `plugin-sdk/pkg/watch`. The CLI imports it too: its expectations wait with `watch.Await`, its toolkit with `watch.Until`."
role = "A general-purpose library with no Sauron concept in it: Until polls a probe until it returns a value, fails or the ctx deadline passes; Await, Check and NotYet build on it."
source = "plugin-sdk/README.md#packages"
+++

This view opens the packages of [plugin-sdk](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#packages) inside a plugin, from what a plugin's main and operations use to how a sentence is written and the protocol Sauron and a plugin agree on. A plugin author imports `extension`; it serves the plugin and holds the operations' one signature. `protocol` is the contract both sides share, and `step/expression` the one lexer both read sentences with. The SDK's internals, `internal/wire` and `internal/relay`, are not for plugin authors.

The boxes in the "Sauron plugin" boundary are the packages of plugin-sdk as a plugin binary, the {{ <ref id="ctr.plugin" /> }}, holds them. The boxes in the "Sauron CLI" boundary are the CLI components that meet them, from [CLI plugin host](@/architecture/components/plugin-host.md) and [CLI integration](@/architecture/components/cli-integration.md). [A plugin call](@/architecture/containers/sauron-plugin.md#a-plugin-call) shows these packages answering the CLI, from the handshake to an operation.

{{ <diagram src="c3-plugin-sdk" alt="Inside a Sauron plugin: the plugin author writes the plugin's main and operations with extension. extension declares sentences and checks operations with step/expression, converts values with step, serves with the handshake of protocol, decodes requests, encodes responses and the settings schema, and checks the schema with internal/wire and installs internal/relay during Configure. protocol holds the host's half of the codec of internal/wire and the code generated from the wire spec. In the Sauron CLI, the extension client calls extension over gRPC, encodes requests and decodes responses and the settings schema with protocol; internal/relay sends each span to the CLI's trace relay; the CLI's runtime compiles sentences from the words of step/expression, and its service building blocks wait with pkg/watch." /> }}

The {{ <ref id="ctx.pluginauthor" /> }} writes a plugin's `main`, which calls `extension.Serve` with its `Factory` and one `WithService` per service. A `Capability` of {{ <ref id="cmp.sdk.extension" /> }} declares its sentence with `expression.MustParse` from {{ <ref id="cmp.sdk.expression" /> }}, and `Serve` refuses an operation whose parameters fail `expression.Accepts`. `extension` converts an operation's parameters with `step.Convert` from {{ <ref id="cmp.sdk.step" /> }}, and re-exports the step types. {{ <ref id="cmp.sdk.protocol" /> }} holds the generated `protocol/extensionpb` of the {{ <ref id="cmp.sdk.api" /> }}.

On the CLI side, the {{ <ref id="cmp.host.client" /> }} calls `Capabilities`, `Configure` and each operation's full gRPC path on `extension`. {{ <ref id="cmp.sdk.relay" /> }} sends each span as it ends, over OTLP, to the {{ <ref id="cmp.host.relay" /> }}. Besides calling plugins with `protocol`, the CLI reads sentences with `step/expression`, which the {{ <ref id="cmp.int.runtime" /> }} uses to build its regular expressions from the `Words`, and its expectations in the {{ <ref id="cmp.int.lifecycle" /> }} wait with `watch.Await` from {{ <ref id="cmp.sdk.watch" /> }}.

A schema is checked on both sides. Each attribute has a type (string, number, bool, list of strings or object), and may be required or sensitive. A name is lower case letters, digits and `_`, starting with a letter; only a string, number or bool may be sensitive; only an object has attributes, at least one; no two attributes may read one `SAURON_PLUGIN_<NAME>_<PATH>` variable (`auth_token` beside `auth.token`). `Serve` refuses a schema that breaks these rules when the plugin starts, and the host refuses it again when it decodes the `Capabilities` response.
