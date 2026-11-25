+++
title = "A second signal cancels the run"
description = "When a second SIGINT or a SIGTERM arrives, the CLI shall cancel the run: skip the scenarios not started and fail the step running in each scenario, which still cleans up."
weight = 16

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-016"
area = "signals"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/service/execution/service_test.go: TestExecutionServiceDrainThenCancel",
  "cli/cmd/signals_test.go: TestEscalatingSignals",
]
+++

When you will not wait for the running steps, a second Ctrl-C, or a SIGTERM from your CI, cancels them, and each scenario still cleans up. The signals escalate: a third SIGINT kills the process.

## Acceptance

- Given a drained run whose scenarios still run, when a second SIGINT arrives, then the running step of each scenario fails and its cleanup runs.
- Given a cancelled run, when a third SIGINT arrives, then the process is killed.

## Verification

`TestExecutionServiceDrainThenCancel` and `TestEscalatingSignals` check it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Commands and flags](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#commands-and-flags).
{% </deep> %}
