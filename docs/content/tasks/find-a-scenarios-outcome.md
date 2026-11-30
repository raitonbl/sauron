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
sauron run --config sauron.yaml --parameter project=group/x --parameter version=1.4.0 smoke report
```

Each run needs a report folder of its own, since a folder that is not empty is refused.

## Find the outcome

1. Open the run's `overview.yaml`. It starts with `apiVersion: sauron.raitonbl.github.io/v1alpha1` and `kind: RunReport`. Its `status` is `running` until the run ends, then `finished`, and its `verdict` is written once it has: `failed` when a scenario did not pass, the run failed or a report file could not be written, `passed` otherwise.
2. In the same file, find the scenario in the list of every scenario, in the order written. Each has its feature file and line, group, folder, outcome and reason.
3. Open that folder. `bdd.txt` shows the scenario as written, each step that ran with its status and duration, then its table or doc string and its error, then the outcome. `Setup` marks a scenario that failed or errored before any step ran, and `Cleanup` one that failed or errored after its last step passed.
4. For more, read the scenario's `overview.yaml` (`kind: ScenarioReport`): its steps, its trace id and where it ran in the engine: the branch and the commit, the merge request with its id and URL, and every workflow run it started or found, each with its id and URL.

## What's next

- [Report directory](@/reference/report-directory.md): every file of the report and what it holds.
- [Telemetry](@/reference/telemetry.md): what a run logs and traces, and what it masks.
