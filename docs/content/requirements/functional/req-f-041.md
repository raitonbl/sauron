+++
title = "A time limit per scenario"
description = "The CLI shall end a scenario that runs longer than `execution.scenario_timeout`, and still clean up after it."
weight = 41

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-041"
area = "language"
priority = "unset"
status = "implemented"
+++

Every scenario has a time limit of its own, so a workflow run that never finishes cannot hold the run forever. A scenario that runs out of time still cleans up, and its reason in the report is `timed-out`.

## Acceptance

- Given a scenario whose workflow run never finishes, when the scenario's timeout passes, then the scenario ends as timed out and its cleanup runs.

## Verification

No named test proves this behaviour, so its status is implemented: the CLI behaves as its source states.

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [The language](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-language) and [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration).
{% </deep> %}
