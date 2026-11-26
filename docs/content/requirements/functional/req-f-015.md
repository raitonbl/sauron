+++
title = "The first SIGINT drains the run"
description = "When the first SIGINT arrives during a run, the CLI shall start no further scenario, skip those waiting or not started with reason drained, and let running ones finish their steps and clean up."
weight = 15

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-015"
area = "signals"
priority = "unset"
status = "implemented"
+++

Ctrl-C stops a run gently: nothing new starts, and what already runs finishes and cleans up after itself. Only a run's scenarios drain: a first SIGINT anywhere else, during `validate`, `vocabulary`, or while `run` starts or stops, cancels the command.

## Acceptance

- Given a run with one scenario running and two waiting, when you press Ctrl-C once, then the two waiting scenarios are skipped as drained and the running one finishes and cleans up.

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Commands and flags](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#commands-and-flags).
{% </deep> %}
