+++
title = "Find a scenario's outcome"
description = "Read a run's report directory to find whether a scenario passed, why it did not, and where in the engine it ran."
weight = 30

[extra]
kind = "task"
audience = ["operator"]
+++

A run leaves the outcome of each scenario in its report directory: a folder per scenario, the files in it, and the one file a script reads.

## Before you begin

A run, and a report folder that does not exist yet or is empty. The report folder is the second argument:

```sh
sauron run --config sauron.yaml --name smoke --set project=group/x --set version=1.4.0 -d smoke --report report
```

Each run needs a report folder of its own, since a folder that is not empty is refused.

## Find the outcome

1. Open the run's `overview.yaml` (`kind: ExecutionReport`) and read its `status` and `verdict`: [The run's overview.yaml](@/reference/report-directory.md#run-overview) says what each value means.
2. In the same file, find the scenario in the list of every scenario, in the order written. Each has its feature file and line, group, folder, outcome and reason.
3. Open that folder and read its `bdd.txt`, which shows the scenario as it ran: [bdd.txt](@/reference/report-directory.md#bdd-txt) says what it holds, `Setup` and `Cleanup` included.
4. For more, read the scenario's `scenario.yaml` (`kind: ScenarioReport`): its steps, its trace id and where it ran in the engine: the branch and the commit with its message and URL, the merge request with its id and URL, and every workflow run it started or found, each with its id and URL.

## What's next

- [Report directory](@/reference/report-directory.md): every file of the report and what it holds.
- [Telemetry](@/reference/telemetry.md): what a run logs and traces, and what it masks.
