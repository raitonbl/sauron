+++
title = "An unknown exporter fails the run"
description = "If `OTEL_TRACES_EXPORTER` holds a value other than `otlp`, `console` or `none`, then the CLI shall fail `sauron run` at start."
weight = 23

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-023"
area = "telemetry"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/app/telemetry/tracing_exporter_test.go: TestNewExporter",
]
+++

A misspelt exporter name stops `sauron run` before any scenario runs, so a run never goes on without the export you asked for.

## Acceptance

- Given `OTEL_TRACES_EXPORTER` set to a name Sauron does not know, when `sauron run` starts, then it fails.

## Verification

`TestNewExporter` checks it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Telemetry](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#telemetry).
{% </deep> %}
