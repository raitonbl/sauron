+++
title = "Only a run records traces"
description = "The CLI shall record traces in `sauron run` only, and read no `OTEL_*` variable in `validate` or `vocabulary`."
weight = 21

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-021"
area = "telemetry"
priority = "unset"
status = "implemented"
+++

Traces describe a run, so checking scenarios or listing the vocabulary records and sends nothing, whatever the environment holds.

## Acceptance

- Given `OTEL_TRACES_EXPORTER=otlp`, when you run `sauron validate`, then no span is recorded or exported.

## Verification

No named test proves the whole of it, so its status is implemented. `TestWithTracing` shows that only a graph built with tracing records spans, and `TestNewValidateFxOptionsBuildsNoExporter` that `validate` builds no exporter whatever `OTEL_TRACES_EXPORTER` says; no test covers `vocabulary`.

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Telemetry](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#telemetry).
{% </deep> %}
