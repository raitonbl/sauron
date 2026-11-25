+++
title = "A folder of its own for each scenario's report"
description = "The CLI shall write the report of each scenario to a folder of its own under the report directory."
weight = 1

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-001"
area = "report"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/service/execution/report_directories_test.go: TestScenarioDirectories",
  "integration-test/cli_test.go: TestRunWritesReport",
]
origin = "reverse-engineered"
reviewed = false
+++

## Rationale

{% <callout kind="inferred"> %}
The repository states the layout, not its reason. The likely one: scenarios run in parallel, and a folder each keeps one scenario's steps, logs and traces together.
{% </callout> %}

## Acceptance

- Given a feature file or a book, when `sauron run` writes its report, then each scenario has one folder, named after its feature file and its own name.
- Given two scenarios whose folders would have the same path, letter case aside, when the run starts, then the later one is numbered.

## Verification

`TestScenarioDirectories` checks every planned scenario's folder, the numbered ones included. `TestRunWritesReport` runs the built binary on a book and finds each scenario's folder.

{% <deep title="Source"> %}
The layout and the naming rules are in the CLI README, under [Units of test](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#units-of-test) and [Report directory](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#report-directory).
{% </deep> %}
