+++
title = "Waiting for a permit"
description = "While a scenario or a group waits for a permit, the CLI shall show it as `Waiting`, and skip it without running if the run is drained or cancelled first."
weight = 19

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-019"
area = "concurrency"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/service/execution/suite_admission_test.go: TestSuiteAdmissionQueue",
  "cli/internal/service/execution/suite_admission_test.go: TestSuiteAdmissionEndsBeforeASuiteIsAdmitted",
]
+++

Permits go first come, first served: the groups first, in the order of their names, then the scenarios in no group. A scenario that never got its turn before you stopped the run is skipped, not failed.

## Acceptance

- Given a scenario waiting for a permit, when the run is drained, then the scenario is skipped as drained without running.

## Verification

`TestSuiteAdmissionQueue` and `TestSuiteAdmissionEndsBeforeASuiteIsAdmitted` check it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Units of test](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#units-of-test).
{% </deep> %}
