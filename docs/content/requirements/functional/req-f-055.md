+++
title = "The last result is checked, the exit code never fails"
description = "The CLI shall keep the exit code, output and error output of the last program or container a scenario ran for the result sentences, never failing a step on the exit code alone."
weight = 55

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-055"
area = "programs"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/integration/builtin/toolkit_runs_test.go: TestToolkitRuns",
]
+++

You assert the result you expect, a non-zero exit code included, with `the exit code should be {int}` and the output sentences. A step that runs a program fails only when it cannot start, writes more than `execution.commands.max_output` or outlives its scenario. With no result, the result sentences fail saying nothing has run.

## Acceptance

- Given a script that exits with 3, when the scenario runs it and then checks the exit code 3, then both steps pass.

## Verification

`TestToolkitRuns` checks it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [The language](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-language).
{% </deep> %}
