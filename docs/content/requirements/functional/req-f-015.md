+++
title = "Stop gracefully"
description = "When a signal arrives during a run, the CLI shall stop the run by degrees: a first SIGINT drains it, a second SIGINT or a SIGTERM cancels it, and every scenario that ran still cleans up."
weight = 15

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-015"
area = "signals"
priority = "should"

[[extra.criteria]]
id = "REQ-F-015.1"
given = "a run with one scenario running and two waiting"
when = "you press Ctrl-C once"
then = "the two waiting scenarios are skipped as drained and the running one finishes and cleans up"

[[extra.criteria]]
id = "REQ-F-015.2"
given = "a drained run whose scenarios still run"
when = "a second SIGINT arrives"
then = "the running step of each scenario fails and its cleanup runs"

[[extra.criteria]]
id = "REQ-F-015.3"
given = "a run"
when = "a SIGTERM arrives"
then = "the run is cancelled as by a second SIGINT"
+++

Operating safely: stopping a run, by hand or from a CI job that is cancelled, must not leave branches, merge requests or pipelines behind.

{% <deep title="Source"> %}
The exact values are in the CLI README, under [Commands and flags](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#commands-and-flags).
{% </deep> %}
