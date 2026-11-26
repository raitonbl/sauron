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

Traces describe a run, so checking scenarios or listing the vocabulary records and prints no span, whatever the environment holds.

## Acceptance

- Given `OTEL_TRACES_EXPORTER=console`, when you run `sauron validate` or `sauron vocabulary`, then no span is recorded or printed.

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Telemetry](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#telemetry).
{% </deep> %}
