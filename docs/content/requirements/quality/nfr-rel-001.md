+++
title = "A report that survives a stop"
description = "The CLI shall rewrite the report files as a run goes, so a run that stops leaves what it reached."
weight = 201

[extra]
kind = "requirement"
audience = ["operator", "developer"]
level = "detail"
id = "NFR-REL-001"
area = "report"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/service/execution/report_test.go: TestRunOverviewWriter",
]
+++

A run that stops before its end still leaves a report directory that shows which scenarios ran and how far they got.

## Acceptance

- Given a run that is still going, when you read its `overview.yaml`, then its status is `running` and the scenarios finished so far are there.

## Verification

`TestRunOverviewWriter` checks it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Report directory](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#report-directory).
{% </deep> %}
