+++
title = "Structured logs, Sauron's and its plugins'"
description = "The CLI shall write its log lines and its plugins' as ECS JSON on the error output, keeping the standard output for the command's output."
weight = 101

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "NFR-OBS-001"
area = "logs"
priority = "should"

[[extra.criteria]]
id = "NFR-OBS-001.1"
given = "any command"
when = "it logs"
then = "each log line it writes to the error output is one ECS JSON object with `service.name` and `service.version`"

[[extra.criteria]]
id = "NFR-OBS-001.2"
given = "a plugin operation that logs while a scenario runs"
when = "the run ends"
then = "the line is in that scenario's `logs.jsonl`"
+++

Operating it: a run inside a pipeline is diagnosed from its logs, and a script must read the output without filtering them out.

{% <deep title="Source"> %}
The exact values are in the CLI README, under [Telemetry](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#telemetry).
{% </deep> %}
