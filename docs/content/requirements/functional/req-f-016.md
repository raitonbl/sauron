+++
title = "Trace a run"
description = "The CLI shall record one trace per scenario of a run and write every span to the report, in the folder of the scenario whose trace it carries."
weight = 16

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-016"
area = "traces"
priority = "could"

[[extra.criteria]]
id = "REQ-F-016.1"
given = "a scenario of three steps"
when = "the run ends"
then = "its trace holds a `scenario <name>` span with three `step <text>` spans under it, none nested in another"

[[extra.criteria]]
id = "REQ-F-016.2"
given = "a scenario that ran"
when = "you read its `overview.yaml`"
then = "its trace id is in it"

[[extra.criteria]]
id = "REQ-F-016.3"
given = "a run of two scenarios"
when = "it ends"
then = "each scenario's folder holds the spans and the log lines of its own trace, and the root holds the others"

[[extra.criteria]]
id = "REQ-F-016.4"
given = "a plugin that records a span during a step"
when = "the run ends"
then = "the span is in the scenario's `traces.jsonl`, in the scenario's trace"
+++

CI tests wait on outside systems; when one is slow or fails, the trace shows which step, which request and which plugin call.

{% <deep title="Source"> %}
The exact values are in the CLI README, under [Telemetry](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#telemetry) and [Report directory](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#report-directory).
{% </deep> %}
