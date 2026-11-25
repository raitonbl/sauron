+++
title = "A scenario overview that says where it ran"
description = "The CLI shall write each scenario's `overview.yaml` (kind `ScenarioReport`) with its status, outcome, reason, times, trace id and steps, and add where it ran in the engine as soon as a step learns it."
weight = 4

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-004"
area = "report"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/service/execution/report_test.go: TestScenarioOverviewWriter",
  "cli/internal/integration/initializer_test.go: TestNewInitializerReportsFactsWhileAStepRuns",
]
+++

Each scenario's own file tells you how it ended and why, step by step. The branch, the commit, the merge request and the workflow runs it started or found appear while the step that found them still waits, so a workflow run's URL is there during the run.

## Acceptance

- Given a step that found a workflow run and still waits on it, when you read the scenario's `overview.yaml`, then the workflow run's id and URL are in it.

## Verification

`TestScenarioOverviewWriter` and `TestNewInitializerReportsFactsWhileAStepRuns` check it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Report directory](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#report-directory).
{% </deep> %}
