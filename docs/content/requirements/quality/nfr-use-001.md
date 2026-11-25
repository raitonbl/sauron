+++
title = "No colour in the final output"
description = "The CLI shall print the final output of `sauron run` without colour."
weight = 501

[extra]
kind = "requirement"
audience = ["operator", "developer"]
level = "detail"
id = "NFR-USE-001"
area = "output"
priority = "unset"
status = "implemented"
+++

The summary reads the same in a terminal, a CI log or a file. It is meant for people; scripts read the report's `overview.yaml`.

## Acceptance

- Given a run in a terminal, when it ends, then its summary on the output holds no colour codes.

## Verification

No named test proves this behaviour, so its status is implemented: the CLI behaves as its source states.

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Commands and flags](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#commands-and-flags).
{% </deep> %}
