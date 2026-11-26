+++
title = "One trace per scenario"
description = "The CLI shall record one root span per run and one trace per scenario, linked to it, with a span per step that holds the step's HTTP requests and plugin calls."
weight = 24

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-024"
area = "telemetry"
priority = "unset"
status = "implemented"
+++

In your tracing tool a scenario reads as a sequence of steps, each with the requests it made and the plugin calls it ran. The scenario's span ends after its cleanup, and its trace id is in its `overview.yaml`.

## Acceptance

- Given a scenario of three steps, when the run ends, then its trace holds a `scenario <name>` span with three `step <text>` spans under it, none nested in another.

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Telemetry](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#telemetry).
{% </deep> %}
