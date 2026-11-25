+++
title = "Scenarios in no group run in parallel"
description = "The CLI shall run scenarios in no group in parallel, at most max(N - G, 1) at once, N being `execution.concurrency` lowered to the selected engine's `concurrency` and G the number of groups."
weight = 17

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-017"
area = "concurrency"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/service/execution/suite_admission_test.go: TestSuiteAdmissionConcurrency",
  "cli/internal/app/config/configuration_test.go: TestConfigurationConcurrency",
]
+++

One number sets how much a run asks of your engine at once, and an engine's own `concurrency` can lower it. Ungrouped scenarios may overlap and run in any order, even within one feature file, so they must not depend on each other. Each row of a Scenario Outline is a scenario of its own.

## Acceptance

- Given `execution.concurrency` 4, one group and no engine cap, when the run starts, then at most three scenarios in no group run at once.

## Verification

`TestSuiteAdmissionConcurrency` and `TestConfigurationConcurrency` check it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Units of test](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#units-of-test) and [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration).
{% </deep> %}
