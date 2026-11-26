+++
title = "Plugin spans relayed through Sauron"
description = "The CLI shall relay a plugin's spans, which continue the scenario's trace, into the report's `traces.jsonl` and, when `OTEL_TRACES_EXPORTER` is `console`, onto the error output, with its own spans."
weight = 103

[extra]
kind = "requirement"
audience = ["operator", "developer"]
level = "detail"
id = "NFR-OBS-003"
area = "traces"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/integration/plugin/trace_relay_test.go: TestTraceRelayExport",
  "cli/internal/integration/plugin/extension_client_test.go: TestExtensionClientConfigureRelaysTraces",
  "cli/internal/app/telemetry/fx_test.go: TestWithTracing",
]
+++

A plugin's work shows in the same trace as the step that called it, with no telemetry settings given to the plugin. Plugins send no spans before they are configured, so their launch is not traced by them.

## Acceptance

- Given a plugin that records a span during a step, when the run ends, then the span is in the scenario's `traces.jsonl`, in the scenario's trace.

## Verification

`TestTraceRelayExport`, `TestExtensionClientConfigureRelaysTraces` and `TestWithTracing` check it, the last with a relayed span written to `traces.jsonl`; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Telemetry](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#telemetry) and [Plugins](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#plugins-internalintegrationplugin).
{% </deep> %}
