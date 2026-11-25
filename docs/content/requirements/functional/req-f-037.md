+++
title = "Dynamic values filled when a step runs"
description = "When a step runs, the CLI shall fill the dynamic values in its values, table cells and doc string from the scenario's data, and fail the step if a filled value is not of its type."
weight = 37

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-037"
area = "language"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/integration/runtime/parameter_types_test.go: TestParameterTypeValueFills",
  "cli/internal/integration/runtime/dynamic_values_data_test.go: TestData",
]
+++

A step can use what the run knows: the parameters, the configuration's public view, the repository, the engine, the branch and the commit, the merge request, the workflow run, the scenario's values and its files. A value filled as text its type refuses fails the step, naming what it was filled as.

## Acceptance

- Given a bare `{duration}` value whose dynamic value fills to text that is not a duration, when the step runs, then it fails naming the filled text.

## Verification

`TestParameterTypeValueFills` and `TestData` check it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [The language](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-language).
{% </deep> %}
