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
status = "verified"
verified_by = [
  "cli/internal/usecase/fx_test.go: TestNewValidateFxOptionsBuildsNoExporter",
  "cli/internal/usecase/fx_test.go: TestNewVocabularyFxOptionsBuildsNoExporter",
  "cli/internal/app/telemetry/fx_test.go: TestWithTracing",
]
+++

Traces describe a run, so checking scenarios or listing the vocabulary records and prints no span, whatever the environment holds.

## Acceptance

- Given `OTEL_TRACES_EXPORTER=console`, when you run `sauron validate` or `sauron vocabulary`, then no span is recorded or printed.

## Verification

`TestNewValidateFxOptionsBuildsNoExporter` and `TestNewVocabularyFxOptionsBuildsNoExporter` build the graphs of `validate` and `vocabulary` with `console`, the one value that builds an exporter, and with a value Sauron ignores, and find that neither graph holds OpenTelemetry's recording tracer provider. `TestWithTracing` shows that only a graph built with tracing records spans. The files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Telemetry](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#telemetry).
{% </deep> %}
