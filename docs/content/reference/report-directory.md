+++
title = "Report directory"
description = "The files a run writes to its report directory: the run's overview, then a folder per scenario with its report, its steps, its log lines and its spans."
weight = 60

[extra]
kind = "reference"
audience = ["operator", "developer"]
+++

`sauron run` writes everything it knows about a run into a folder. What it prints is for people; the folder is for a script, and for you when a scenario did not pass and you want to know where it stopped. The [Containers](@/concepts/architecture/containers.md#report-directory) shows who writes the folder and who reads it.

## Where it is written {#report-directory}

`run -d` and `run --git` write their report to `--report <dir>`: a folder that does not exist is made, with its parents, and one that is not empty is refused before anything runs. Without `--report`, they write it to a folder of their own in the system's temporary folder, `sauron-report-` and random digits, removed once the run ends. `run -p` writes it with the execution, as below, and copies it to `--report <dir>` when given ([`sauron run`](@/reference/commands.md#sauron-run)). An execution of the home, the web app's or `run -p`'s, always writes to `<home>/executions/<project>/<execution-id>/report`, which the server makes when it creates the execution and deletes with it ([The web app](@/concepts/web-app.md#executions-kept)); it outlives a restart of the server. The files are rewritten as the run goes, whenever the report has caught up with the run and a scenario's when it finishes, so a run that stops leaves what it reached.

```text
<report-dir>/
├── overview.yaml                     ExecutionReport
├── traces.jsonl                      the spans of no scenario's trace
├── logs.jsonl                        the log lines of no scenario's trace
└── [<project>/][<folder>/]<feature>/<scenario>/
    ├── scenario.yaml                 ScenarioReport
    ├── bdd.txt
    ├── traces.jsonl                  the spans of the scenario's trace
    └── logs.jsonl                    the log lines of the scenario's trace
```

## The run's overview.yaml {#run-overview}

The run's `overview.yaml` (`apiVersion: sauron.raitonbl.github.io/v2`, `kind: ExecutionReport`) holds the run's id and `name` (the run's name, see [`sauron run`](@/reference/commands.md#sauron-run)), the CLI's version and commit, `status` (`running` until the run ends, then `finished`), `drained` and `drainedAt`, the `verdict` once it finished (`failed` when a scenario did not pass, the run failed or a report file could not be written, `passed` otherwise), the run's error (a report file that could not be written included), its times, the configuration without its secrets, the plugins (name and file), the totals, and every scenario in the order written with its feature file and line, group, preset, folder, outcome and reason; `parameters` holds the values of the scenarios with no preset, and `presetParameters` those of each preset, by name. This is what a script reads; the output is for people.

Every file of the report carries the same `apiVersion`. Version `v2` differs from `v1` in one case: a scenario that a drain or a cancel kept from starting is `CANCELLED` with its error, where `v1` recorded it `SKIPPED`. A report written before keeps `v1`.

## A scenario's scenario.yaml {#scenario-yaml}

A scenario's `scenario.yaml` (`kind: ScenarioReport`) holds its name, feature file and line, tags, group, its `preset` (left out when its tag names no preset file) and, with one, the `parameters` it ran with, `status` (`pending`, `waiting`, `running`, `finished`), outcome, reason (`undefined`, `timed-out`, `no-steps`, `drained`; an undefined or pending step, or a setup error, errors the scenario), error (when it failed or errored, and when a drain or a cancel kept it from starting: it is then `CANCELLED` with the error `runner: run drained`, or one that starts with `runner: run cancelled`), when it waited, started and finished, its duration and trace id, where it ran in the engine, and each step with its keyword as written, its text, status, duration and error, and, when the step failed on a mismatch, what the check expected and what it found (`expected`, `actual`), masked as errors are.

Where it ran is each key left out until a step learns it: `branch`, `commit`, `commitMessage` (the commit message's first line), `commitUrl` (the commit's page on the Git host), `mergeRequest` (`id`, `url`), `gitEvent` (`push` or `merge_request`) and `gitEventDate`, and `workflow`, every run the scenario started or found, in order, each `{id, url}`. They are written as soon as the report has caught up with the run after a step changes them, and again when the step ends, so a run's URL is there while the step that found it still waits on it. Times are UTC.

## bdd.txt {#bdd-txt}

`bdd.txt` holds the scenario as written, each step that ran with its status and duration, then its table or doc string and its error; `Setup` when the scenario failed or errored before any step ran, whether or not it started (its steps are then all skipped), `Cleanup` when it failed or errored after its last step passed; then the outcome.

## traces.jsonl {#traces-jsonl}

`traces.jsonl` is OTLP JSON Lines, one span per line with its resource and scope, ids in hex, as a collector reads them (see [Traces](@/reference/telemetry.md#traces)). A scenario's file holds the spans of its trace, its plugins' among them, from its start to its end; the root's holds the others: the command's span, `discover`, `parse`, and whatever ended before the run started (the plugins' launch). Each line is written as its span ends.

## logs.jsonl {#logs-jsonl}

`logs.jsonl` holds the log lines as on stderr, ECS JSON Lines, at `log.level`, with the secrets masked as `***` (see [What is masked](@/reference/telemetry.md#what-is-masked)). A scenario's file holds the lines that carry its `trace.id`, the root's the others; the lines logged before the run's file opens are not written (see [Logs](@/reference/telemetry.md#logs)).

## The folders {#folders}

The folders are named after the feature file and the scenario. A feature file at the project's root names its folder without `.feature`: `a.feature`'s scenarios are in `[<project>/]a/<scenario>/`. A feature file one folder down keeps its folder and its extension: `sub/a.feature`'s scenarios are in `[<project>/]sub/a.feature/<scenario>/`, apart from the folders of a root file such as `sub.feature`, whose scenarios are in `[<project>/]sub/<scenario>/`. A scenario of `sub.feature` named `a.feature` would get the folder that holds `sub/a.feature`'s scenarios, so it gets `[2]` as below and neither folder holds the other. A project whose feature files are all at its root keeps the folders it always had. The scenario's name has every run of characters other than letters, digits, `-`, `_` and `.` turned into one `-`, is cut to 100 bytes and loses a `-` or `.` at either end (`scenario` when nothing is left). A folder whose path is another's, letter case aside (another row of an outline whose name has no placeholder, say), gets `[2]`, then `[3]` and so on, in the order written.

## What is not written {#what-is-not-written}

Nothing that may be secret is written: the configuration without tokens, passwords or plugin settings; errors, and the spans' names, status, attributes, events and links, with the secrets masked as `***` (see [What is masked](@/reference/telemetry.md#what-is-masked)); a span's `url.full` without its query.

## A file that cannot be written {#write-errors}

A file that cannot be written fails the run, once it ran, and changes no scenario's outcome.
