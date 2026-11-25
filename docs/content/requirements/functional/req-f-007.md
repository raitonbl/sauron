+++
title = "A report that cannot be written fails the run"
description = "If a report file cannot be written, then the CLI shall fail the run once it ran, and change no scenario's outcome."
weight = 7

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-007"
area = "report"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/service/execution/report_test.go: TestReportDirectoryWriterFailureFailsTheRun",
]
+++

A report you cannot rely on is never passed off as a success: the run fails and its verdict says so, while each scenario keeps the outcome it had.

## Acceptance

- Given a report file that cannot be written during a run, when the run ends, then `sauron run` fails and every scenario keeps its outcome.

## Verification

`TestReportDirectoryWriterFailureFailsTheRun` checks it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Report directory](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#report-directory).
{% </deep> %}
