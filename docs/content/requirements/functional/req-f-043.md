+++
title = "Each scenario cleans up after itself"
description = "When a scenario ends, whatever its outcome, the CLI shall delete the branches it created and cancel or stop its unfinished pipelines, workflow runs and Argo workflows."
weight = 43

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-043"
area = "cleanup"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/integration/service/lifecycle/undo_test.go: TestUndoRun",
  "cli/internal/integration/builtin/gitlab/engine_lookup_test.go: TestFinderRecordUndoesTheRunningPipeline",
  "cli/internal/integration/builtin/github/engine_lookup_test.go: TestFinderRecordUndoesTheRunningRun",
  "cli/internal/integration/builtin/argo/argo_test.go: TestRecorderRecordUndoesTheRunningWorkflow",
]
+++

Running scenarios leaves nothing behind on your Git host or engine, even when a scenario fails, times out or is interrupted. A commit pushed to a branch that already existed is never undone.

## Acceptance

- Given a scenario that created a branch and started a pipeline that still runs, when the scenario fails, then the branch is deleted and the pipeline is cancelled.

## Verification

`TestUndoRun`, `TestFinderRecordUndoesTheRunningPipeline`, `TestFinderRecordUndoesTheRunningRun` and `TestRecorderRecordUndoesTheRunningWorkflow` check it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration).
{% </deep> %}
