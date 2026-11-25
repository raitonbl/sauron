+++
title = "A live table that fits the terminal"
description = "Where `--progress live` applies, the CLI shall redraw the table in place, move each finished scenario with its error to the scrollback, and fit the table to the terminal without hiding its footer."
weight = 13

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-013"
area = "progress"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/cmd/cmd_run_progress_table_rendering_test.go: TestLiveTableRenderer",
  "cli/internal/cmd/cmd_run_progress_table_rendering_test.go: TestLiveTableRendererLogLine",
]
+++

In a terminal you watch the scenarios still to finish at the bottom, while finished ones scroll away with their errors and log lines print above the table. A narrow terminal shortens `NAME` first, and a short one hides the pending, then the running scenarios, then the header, and counts what it hides.

## Acceptance

- Given a terminal too short for every row, when the table is redrawn, then the pending scenarios are hidden first, counted on a line, and the footer stays.

## Verification

`TestLiveTableRenderer` and `TestLiveTableRendererLogLine` check it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Commands and flags](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#commands-and-flags).
{% </deep> %}
