+++
title = "The protocol"
description = "What Sauron and a plugin agree on: the handshake and its version, the order of the calls, how a plugin's spans and log lines reach Sauron."
weight = 5

[extra]
kind = "narrative"
audience = ["plugin-author", "developer"]
level = "detail"
+++

Sauron starts a plugin as a separate process and talks to it over gRPC, served with HashiCorp go-plugin. With the SDK you never write this part: `Serve` does. This page tells you what happens, in what order, for a plugin written in Go or in any other language.

{% <takeaways> %}
- A host and a plugin of different protocol versions are refused at the handshake.
- Sauron reads a plugin's sentences and settings schema first, with no settings; only a run configures it.
- A plugin's spans and log lines come back through Sauron.
{% </takeaways> %}

## What you need

The SDK's `protocol` package holds the handshake, and its `api/` folder the contract, in [extension.proto](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/api/sauron/extension/v1/extension.proto). The contract's package is `sauron.extension.v1`.

## The handshake

The handshake carries the protocol version, which is 5 today. Version 3 moved the sentences before `Configure`; version 4 renamed the proto package to `sauron.extension.v1`, which changes every gRPC method path; version 5 adds the settings schema to the `Capabilities` response. A host of another version is refused: `incompatible API version … Plugin version: 5, Client versions: [2]`.

## The order of the calls

1. After the handshake, Sauron calls `Capabilities`, with no settings. The answer is the plugin's sentences and the schema of its settings, the same whatever the settings. Every command that needs the sentences (`run`, `validate`, `vocabulary`) does this.
2. Sauron checks the plugin's settings against the schema, with no call to the plugin.
3. Only to run scenarios, Sauron calls `Configure` once, with the checked settings and the trace broker ID. Settings the plugin rejects come back as diagnostics, not as an RPC error.
4. The operations answer `FAILED_PRECONDITION` until `Configure` has succeeded.

An operation is any RPC with the signature `rpc Name(sauron.extension.v1.OperationRequest) returns (sauron.extension.v1.OperationResponse)`, in a service of its own. A sentence names its operation by its full path, such as `/acme.registry.v1.RegistryService/ImageShouldExist`, and Sauron invokes that path. The request carries the scenario's values, its Git ref, its workflow run and its files; the response carries an error, empty when the check held, and the changes the operation made to values and files, applied in order before the step ends. How the SDK serves a call is on [Serving a plugin call](@/architecture/containers/sauron-plugin/serving-a-plugin-call.md).

Arguments travel typed: a value, a duration, a table as its header and rows, a doc string with its media type.

## Spans and log lines

Sauron serves the OTLP trace service on a go-plugin broker and sends its ID in `Configure`; the plugin sends each span there as it ends, with no retries, and Sauron ends it on its own span processors. A broker ID of 0 means Sauron records no traces. Neither side traces go-plugin's own services.

A plugin's stderr goes through Sauron's logger, so a line carrying a trace id lands in its scenario's `logs.jsonl`. Why a plugin gets none of Sauron's environment is in {{ <ref id="ADR-0015" /> }}.

## What you get

A plugin that follows the order above is one Sauron can launch, read, check and run, with the spans of its operations in the scenario's trace.

{% <deep title="Exact rules"> %}
- [Protocol](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#protocol) in the Plugin SDK README: the handshake, the argument encoding, the order of the calls and the relay.
- [extension.proto](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/api/sauron/extension/v1/extension.proto): every message and field.
- [Plugins](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#plugins-internalintegrationplugin) in the CLI README: Sauron's side.
{% </deep> %}
