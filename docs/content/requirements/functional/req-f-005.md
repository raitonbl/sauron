+++
title = "A readable account of each scenario"
description = "The CLI shall write each scenario's `bdd.txt` with the scenario as written, each step that ran with its status, duration and error, a Setup or Cleanup section when it failed there, and its outcome."
weight = 5

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-005"
area = "report"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/service/execution/report_test.go: TestScenarioBDDWriter",
]
+++

When a scenario fails, one text file shows where: before its first step ran (Setup), in a step, or after its last step passed (Cleanup), with the error next to it.

## Acceptance

- Given a scenario that failed after its last step passed, when you open its `bdd.txt`, then it shows a Cleanup section with the error.
- Given a scenario that failed before any step ran, when you open its `bdd.txt`, then it shows a Setup section.

## Verification

`TestScenarioBDDWriter` checks it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Report directory](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#report-directory).
{% </deep> %}
