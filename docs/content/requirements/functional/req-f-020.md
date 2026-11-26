+++
title = "A bad group fails the run before it starts"
description = "If a scenario belongs to two groups, or a group name holds `,`, `~` or `&&`, then the CLI shall fail `sauron run` before any scenario runs."
weight = 20

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-020"
area = "concurrency"
priority = "unset"
status = "implemented"
+++

A mistake in the group tags is caught before anything reaches your Git host or engine. Those characters are refused because godog would read the tag filter as an expression.

## Acceptance

- Given a scenario tagged with two different groups, when `sauron run` starts, then it fails and no scenario runs.

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Units of test](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#units-of-test).
{% </deep> %}
