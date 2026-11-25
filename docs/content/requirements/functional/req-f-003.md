+++
title = "A run overview for scripts"
description = "The CLI shall write the run's `overview.yaml` (kind `RunReport`) at the root of the report directory, with its status, its verdict once it finished, its totals and every scenario in the order written."
weight = 3

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-003"
area = "report"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/service/execution/report_test.go: TestRunOverviewWriter",
  "cli/internal/service/execution/monitors_test.go: TestScenarioResultCollector",
]
+++

Scripts read this file, not the printed output: it says whether the run is still going, how it ended and where each scenario's folder is. Its verdict is `failed` when a scenario did not pass, the run failed or a report file could not be written, and `passed` otherwise.

## Acceptance

- Given a run that finished with one failed scenario, when a script reads the run's `overview.yaml`, then its status is `finished` and its verdict is `failed`.
- Given scenarios in groups and in none, when the run is reported, then they are listed in the order written.

## Verification

`TestRunOverviewWriter` and `TestScenarioResultCollector` check it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Report directory](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#report-directory) and [Units of test](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#units-of-test).
{% </deep> %}
