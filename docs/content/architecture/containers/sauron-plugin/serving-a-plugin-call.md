+++
title = "Serving a plugin call"
description = "When a step calls a plugin's sentence, the plugin decodes the request, runs the operation behind the sentence and returns its changes and its error, which the CLI applies before the step ends."
weight = 1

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
role = "What a step works with: the value types (Table, DocString, Glob, Date, Size), Convert, and the run so far: `GitRef`, `Workflow`, `MergeRequest`, the Values and Files interfaces."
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
details = "Go, gRPC. Package `plugin-sdk/protocol`. A host of another protocol version is refused at the handshake. Version 5 carries the settings schema in the `Capabilities` response; version 4 renamed the proto package to `sauron.extension.v1`, which changes every gRPC method path."
role = "What Sauron and a plugin agree on: Handshake at protocol version 5, Kind, Propagator, the generated extensionpb, and the host's half of the codec (EncodeRequest, DecodeResponse, DecodeSchema)."
page = "extend/plugin-contract.md#protocol"

[[extra.elements]]
id = "cmp.sdk.api"
name = "Wire spec"
type = "Component"
details = "Protocol Buffers, buf. Module `plugin-sdk/api`. `make plugin-sdk/proto` generates `protocol/extensionpb`."
role = "The protobuf contract, one buf module laid out by package under api/sauron/extension/v1. The gRPC code is generated where its go_package says, protocol/extensionpb."
page = "extend/plugin-contract.md#protocol"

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
page = "extend/plugin-contract.md#protocol"

[[extra.elements]]
id = "cmp.sdk.watch"
name = "pkg/watch"
type = "Component"
details = "Go. Package `plugin-sdk/pkg/watch`. The CLI imports it too: its expectations wait with `watch.Await`, its toolkit with `watch.Until`."
role = "A general-purpose library with no Sauron concept in it: Until polls a probe until it returns a value, fails or the ctx deadline passes; Await, Check and NotYet build on it."
source = "plugin-sdk/README.md#packages"
+++

Serving a plugin call starts when a step matches a plugin's sentence and ends when the CLI has applied the plugin's response. It runs inside the [Sauron plugin](@/architecture/containers/sauron-plugin/_index.md), on the packages of [plugin-sdk](@/extend/building-a-plugin.md#packages), once [Hosting plugins](@/architecture/containers/sauron-cli/hosting-plugins.md) has launched and configured the plugin; the step that calls the sentence is in [Executing a step](@/architecture/containers/sauron-cli/executing-a-step.md). A plugin author imports `extension`; it serves the plugin and holds the operations' one signature. `protocol` is the contract both sides share, and `step/expression` the one lexer both read sentences with. The SDK's internals, `internal/wire` and `internal/relay`, are not for plugin authors.

The boxes in the "Sauron plugin" boundary are the packages of plugin-sdk as a plugin binary, the {{ <ref id="ctr.plugin" /> }}, holds them. The boxes in the "Sauron CLI" boundary are the CLI components that meet them, from [Hosting plugins](@/architecture/containers/sauron-cli/hosting-plugins.md) and [Executing a step](@/architecture/containers/sauron-cli/executing-a-step.md).

{{ <diagram src="c3-plugin-sdk" alt="Inside a Sauron plugin: the plugin author writes the plugin's main and operations with extension. extension declares sentences and checks operations with step/expression, converts values with step, serves with the handshake of protocol, decodes requests, encodes responses and the settings schema, and checks the schema with internal/wire and installs internal/relay during Configure. protocol holds the host's half of the codec of internal/wire and the code generated from the wire spec. In the Sauron CLI, the extension client calls extension over gRPC, encodes requests and decodes responses and the settings schema with protocol, and parses each sentence Capabilities returns with step/expression; internal/relay sends each span to the CLI's trace relay; the CLI's runtime compiles sentences from the words of step/expression, and its service building blocks wait with pkg/watch." /> }}

The {{ <ref id="ctx.pluginauthor" /> }} writes a plugin's `main`, which calls `extension.Serve` with its `Factory` and one `WithService` per service. A `Capability` of {{ <ref id="cmp.sdk.extension" /> }} declares its sentence with `expression.MustParse` from {{ <ref id="cmp.sdk.expression" /> }}, and `Serve` refuses an operation whose parameters fail `expression.Accepts`. `extension` converts an operation's parameters with `step.Convert` from {{ <ref id="cmp.sdk.step" /> }}, and re-exports the step types. {{ <ref id="cmp.sdk.protocol" /> }} holds the generated `protocol/extensionpb` of the {{ <ref id="cmp.sdk.api" /> }}.

On the CLI side, the {{ <ref id="cmp.host.client" /> }} calls `Capabilities`, `Configure` and each operation's full gRPC path on `extension`. {{ <ref id="cmp.sdk.relay" /> }} sends each span as it ends, over OTLP, to the {{ <ref id="cmp.host.relay" /> }}. Besides calling plugins with `protocol`, the CLI reads sentences with `step/expression`: the client parses each sentence that `Capabilities` returns with `expression.Parse`, so a pattern it refuses fails the plugin's launch, and the {{ <ref id="cmp.int.runtime" /> }} builds its regular expressions from the `Words`, and its expectations in the {{ <ref id="cmp.int.lifecycle" /> }} wait with `watch.Await` from {{ <ref id="cmp.sdk.watch" /> }}.

## The sequence

{{ <diagram src="seq-plugin-call" alt="A sequence over time of one operation, between the Sauron CLI's runtime, plugin registry, extension client and trace relay and the plugin's extension, internal/wire, step and internal/relay packages. The runtime invokes the plugin's sentence with the filled values; the registry has the client execute the operation with the values, the State's snapshot, its files and their folder, and the Git ref and the workflow run when recorded; the client sends the encoded OperationRequest to the operation's full gRPC path, carrying Sauron's trace. If Configure has not succeeded, extension answers FAILED_PRECONDITION. Otherwise extension decodes the request with internal/wire; when the operation takes the sentence's values as parameters, step converts each to its parameter's type; extension calls the operation on the Extension that Configure built. When Sauron sent a trace broker ID, internal/relay sends each span as it ends to the trace relay, which ends it on Sauron's span processors. If a value does not convert or the operation returns an error, extension answers an error status; otherwise internal/wire encodes the response, the changes made through the values then the Response's, the file changes in the same order and the Error as text, and extension returns the OperationResponse. On an error status, the registry fails the step and applies nothing. On a response, the registry sets or unsets each value on the State in order, then each file, then the Response's error, if any, fails the step." /> }}

1. **The call.** When a step matches a plugin's sentence, {{ <ref id="cmp.int.runtime" /> }} calls it with the filled values. {{ <ref id="cmp.host.registry" /> }} sends the operation with the values, the scenario's snapshot, files and folder, and its Git ref and workflow run when recorded. {{ <ref id="cmp.host.client" /> }} sends the request to the operation's full gRPC path, carrying Sauron's trace.
2. **Before `Configure`.** Until `Configure` has succeeded, {{ <ref id="cmp.sdk.extension" /> }} answers `FAILED_PRECONDITION`, and the step fails.
3. **The request.** `extension` decodes it with {{ <ref id="cmp.sdk.wire" /> }}: the scenario's values, its files by path with their folder, the Git ref, the workflow run and the sentence's values. When the operation takes the sentence's values as parameters, {{ <ref id="cmp.sdk.step" /> }} converts each to its parameter's type.
4. **The operation** runs on what `Configure` built from the settings. A value that does not convert, or an error the operation returns, comes back as an error status: the step fails and nothing is applied.
5. **Spans.** When Sauron sent a broker ID, {{ <ref id="cmp.sdk.relay" /> }} sends each span as it ends to {{ <ref id="cmp.host.relay" /> }}, which ends it on Sauron's span processors.
6. **The response.** `internal/wire` encodes the changes the operation made through the request's values, then those of its response; then the file changes, in the same order; then its error, as text.
7. **Applied.** The changes are applied, values then files, before the step ends; then the error, if any, fails the step.

{% <devlab.details summary="For engineers: the types of a plugin call"> %}
Every operation takes an `OperationRequest` and returns an `OperationResponse`. The plugin's half of the codec is `internal/wire`'s `DecodeRequest` and `EncodeResponse`; the host's is `protocol.EncodeRequest` and `protocol.DecodeResponse`. An error the operation returns, or a value `step.Convert` refuses, is the gRPC status `Unknown`; the error in an `OperationResponse` is the check that failed. An operation logs with `extension.Logger(ctx)`.
{% </devlab.details> %}

## Before the first operation

A plugin's `main` calls `extension.Serve` with its `extension.Factory`: `Capabilities()` and `Schema()` answer the first call, and `New` builds the `extension.Extension` from the settings when `Configure` arrives, or refuses one with an `extension.SettingError`. At `Configure`, `extension` first connects {{ <ref id="cmp.sdk.relay" /> }} to the broker ID Sauron sent, unless it is 0, then calls `New`. Settings `New` refuses, and an `Extension` that lacks an operation of a declared service, come back as diagnostics. A plugin is configured once; a second `Configure` is refused.

A schema is checked on both sides. Each attribute has a type (string, number, bool, list of strings or object), and may be required or sensitive. A name is lower case letters, digits and `_`, starting with a letter; only a string, number or bool may be sensitive; only an object has attributes, at least one; no two attributes may read one `SAURON_PLUGIN_<NAME>_<PATH>` variable (`auth_token` beside `auth.token`). `Serve` refuses a schema that breaks these rules when the plugin starts, and the host refuses it again when it decodes the `Capabilities` response.

## Decisions this workflow follows {#decisions}

Each decision below shapes a step of the sequence above, named after its link.

- {{ <ref id="ADR-0004" /> }}: **The call** reaches the plugin process over gRPC, at the operation's full path.
- {{ <ref id="ADR-0005" /> }}: **Before `Configure`** the operations answer `FAILED_PRECONDITION`: a plugin declares its sentences and schema first, and gets its settings only with `Configure`.
- {{ <ref id="ADR-0017" /> }}: **The request** carries the scenario's files by path with their folder, and **Applied** changes them before the step ends.
- {{ <ref id="ADR-0015" /> }}: **Spans** go back to Sauron's relay, which ends them as its own.
