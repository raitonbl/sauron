+++
title = "Spans exported to a collector or the console"
description = "Where `OTEL_TRACES_EXPORTER` names `otlp` or `console`, the CLI shall export every span of a run with that exporter besides writing it to the report."
weight = 22

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-022"
area = "telemetry"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/app/telemetry/tracing_exporter_test.go: TestNewExporter",
  "cli/internal/app/telemetry/tracing_exporter_test.go: TestOTLPProtocol",
  "cli/internal/app/telemetry/tracing_exporter_test.go: TestNewExporterMasksConsoleSpans",
]
+++

You can send a run's traces to your OpenTelemetry collector, over `grpc` or `http/protobuf` (the default) as `OTEL_EXPORTER_OTLP_[TRACES_]PROTOCOL` says, or print them on the error output. Unset or `none` exports nothing, and the report's `traces.jsonl` files are written in every case.

## Acceptance

- Given `OTEL_TRACES_EXPORTER=console`, when a run goes, then each span is printed as one OTLP JSON line on the error output, above the live table.

## Verification

`TestNewExporter`, `TestOTLPProtocol` and `TestNewExporterMasksConsoleSpans` check it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Telemetry](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#telemetry).
{% </deep> %}
