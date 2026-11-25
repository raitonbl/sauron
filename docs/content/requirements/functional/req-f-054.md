+++
title = "Programs run in a folder of their own"
description = "When a step runs a scenario's file or a jar, the CLI shall run it in a new empty folder under the scenario's, with stdin closed and only the environment `execution.commands` allows."
weight = 54

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-054"
area = "programs"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/integration/builtin/toolkit_runs_test.go: TestToolkitRuns",
]
+++

You can run what a pipeline built and check how it behaves. `jar` uses `JAVA_HOME` when `execution.commands.environment` lists it, else `java` on `PATH`, and a missing java fails the step, naming it.

## Acceptance

- Given a script the scenario downloaded, when the step `file "{string}" is run` runs it, then it runs in a new folder with stdin closed.

## Verification

`TestToolkitRuns` checks it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [The language](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-language).
{% </deep> %}
