+++
title = "Only an empty or missing report directory"
description = "When `sauron run` starts, the CLI shall take as report directory only a folder that is empty or missing, making a missing one with its parents, and refuse any other before anything runs."
weight = 2

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-002"
area = "report"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/cmd/cmd_run_test.go: TestNewRunCmdArguments",
  "cli/internal/service/execution/report_test.go: TestReportDirectoryWriterRefusesNonEmptyDir",
]
+++

A run never writes its report among the files of another. You give it a new or an empty folder, and a missing folder is made for you, its parents included. An empty `<report-dir>` argument is refused too.

## Acceptance

- Given a report directory that holds a file or a folder, when `sauron run` starts, then it fails before any scenario runs.
- Given a report directory that does not exist, when `sauron run` starts, then the folder and its parents are made.

## Verification

`TestNewRunCmdArguments` and `TestReportDirectoryWriterRefusesNonEmptyDir` check it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Report directory](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#report-directory).
{% </deep> %}
