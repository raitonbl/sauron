+++
title = "A verdict per feature file and an exit code"
description = "If a feature file did not pass, then the CLI shall end `sauron run` with a non-zero exit code, a feature file passing only when every one of its scenarios passes."
weight = 10

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-010"
area = "run"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/cmd/cmd_run_test.go: TestRunWith",
  "cli/internal/service/execution/service_test.go: TestExecutionServiceRunFailsOnlyTheFeatureOfAFailingScenario",
]
+++

A pipeline or a script can gate on Sauron's exit code. A failing scenario fails only its own feature file, and the run passes when every feature file does.

## Acceptance

- Given a book where one scenario of one feature file fails, when the run ends, then that feature file fails, the others pass, and the exit code is not zero.

## Verification

`TestRunWith` and `TestExecutionServiceRunFailsOnlyTheFeatureOfAFailingScenario` check it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Commands and flags](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#commands-and-flags) and [Units of test](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#units-of-test).
{% </deep> %}
