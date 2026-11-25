+++
title = "A summary for people when the run ends"
description = "When a run ends, the CLI shall print on the output the table of every finished scenario in the order written, then each failure with where it stopped and its error, then the totals and the report directory."
weight = 11

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-011"
area = "run"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/cmd/cmd_run_test.go: TestRunWith",
]
+++

You see at a glance what passed and, for each failure, whether it stopped in Setup, in a step or in Cleanup. A run that fails as a whole still prints what ran, and one where no scenario finished prints nothing.

## Acceptance

- Given a run with one failed scenario, when it ends, then the output lists the scenarios, then `Failures:` with the failed scenario's step and error, then the totals and the report directory.

## Verification

`TestRunWith` checks it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Commands and flags](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#commands-and-flags).
{% </deep> %}
