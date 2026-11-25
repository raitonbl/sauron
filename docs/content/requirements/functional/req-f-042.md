+++
title = "A cap on the size of a job log"
description = "If a job log file is larger than `execution.logs.max_size`, then the CLI shall fail the step, naming the job and the limit."
weight = 42

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-042"
area = "language"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/integration/builtin/driver_test.go: TestNewDriverFactoryCapsJobLogs",
  "cli/internal/integration/service/expect/expectations_test.go: TestExpectationsReadLog",
]
+++

A step that reads a job's log stops at a size you set, and its message names the job and the limit, which you can raise in the configuration.

## Acceptance

- Given a job `build` whose log is larger than `execution.logs.max_size`, when a step reads that log, then it fails with `job build log: more than execution.logs.max_size`.

## Verification

`TestNewDriverFactoryCapsJobLogs` and `TestExpectationsReadLog` check it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration).
{% </deep> %}
