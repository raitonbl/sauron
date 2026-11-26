+++
title = "A missing value fails the step"
description = "If a dynamic value reads a value the scenario does not have, then the CLI shall fail the step, naming the missing value."
weight = 38

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-038"
area = "language"
priority = "unset"
status = "implemented"
+++

There is no default to hide a typo: a dynamic value that reads a parameter or a value never set stops the step and says which. Dynamic values hold no logic, only fields and the functions `trunc`, `lower`, `upper`, `replace`, `trimPrefix`, `trimSuffix`, `regexQuote` and `printf`.

## Acceptance

- Given a step that reads `.Parameters.base` in a run without that parameter, when the step runs, then it fails naming the missing value.

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [The language](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-language).
{% </deep> %}
