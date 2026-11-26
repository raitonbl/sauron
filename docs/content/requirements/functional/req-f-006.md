+++
title = "Traces and log lines filed by scenario"
description = "The CLI shall write a run's spans to `traces.jsonl` (OTLP JSON Lines) and its log lines to `logs.jsonl` (ECS JSON Lines), in the folder of the scenario whose trace they carry, else at the root."
weight = 6

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-006"
area = "report"
priority = "unset"
status = "implemented"
+++

Each scenario's folder holds its own spans and log lines, its plugins' included, so you can read or load one scenario's telemetry without filtering the rest. The run's own spans, such as discovery and parsing, stay at the root. Every span is written whatever the exporter settings.

## Acceptance

- Given a run of two scenarios, when it ends, then each scenario's folder holds the spans and the log lines of its own trace, and the root holds the others.

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Report directory](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#report-directory) and [Telemetry](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#telemetry).
{% </deep> %}
