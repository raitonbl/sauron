+++
title = "An appended table for CI logs"
description = "Where `--progress append` applies, the CLI shall write the table once, then a scenario's row only when its status changes, and the footer after each finished scenario, when draining starts and after 60s of silence."
weight = 14

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-014"
area = "progress"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/cmd/cmd_run_progress_table_rendering_test.go: TestAppendingTableRendererSilence",
]
+++

In CI the log stays short, because a step change alone writes nothing, and a long wait never leaves the log silent, because the footer comes back every 60 seconds while nothing else was written.

## Acceptance

- Given a scenario that waits for minutes without a change of status, when `--progress append` applies, then the footer is written again every 60 seconds.

## Verification

`TestAppendingTableRendererSilence` checks it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Commands and flags](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#commands-and-flags).
{% </deep> %}
