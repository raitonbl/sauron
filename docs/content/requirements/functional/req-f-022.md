+++
title = "Spans printed on the console, exported nowhere else"
description = "The CLI shall write every span of a run to the error output when `OTEL_TRACES_EXPORTER` is `console`, and to no exporter otherwise, besides writing it to the report."
weight = 22

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-022"
area = "telemetry"
priority = "unset"
status = "implemented"
+++

You can print a run's spans on the error output, masked as the report's files are, and the report's `traces.jsonl` files are written in every case. Sauron sends no span over the network. `OTEL_TRACES_EXPORTER` unset, or set to any other value, `otlp`, `none` and a name Sauron does not know included, is ignored with no error and no warning: the run goes on and its spans go to the files only.

## Acceptance

- Given `OTEL_TRACES_EXPORTER=console`, when a run goes, then each span is printed as one OTLP JSON line on the error output, above the live table.
- Given `OTEL_TRACES_EXPORTER=otlp`, when `sauron run` starts, then it runs, and its spans are in `traces.jsonl` and nowhere else.

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Telemetry](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#telemetry).
{% </deep> %}
