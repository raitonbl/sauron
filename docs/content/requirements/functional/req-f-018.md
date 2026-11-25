+++
title = "A group runs one scenario at a time, in order"
description = "The CLI shall run the scenarios tagged `@sauron_group_<name>` one at a time, in the order written across the run's feature files, the group holding one permit for its whole life."
weight = 18

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-018"
area = "concurrency"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/service/execution/service_test.go: TestExecutionServiceRunsAGroupInOrder",
  "cli/internal/service/execution/service_test.go: TestExecutionServiceGroupHoldsItsPermit",
]
+++

Scenarios that must not overlap go in a group: they run one after another, in the order you wrote them, while ungrouped scenarios run beside them. The tag may sit on the Feature, a Rule, the Scenario or Outline, or an Examples table.

## Acceptance

- Given two scenarios of the group `release` in two feature files, when the run starts, then the one written first finishes before the other starts.

## Verification

`TestExecutionServiceRunsAGroupInOrder` and `TestExecutionServiceGroupHoldsItsPermit` check it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Units of test](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#units-of-test).
{% </deep> %}
