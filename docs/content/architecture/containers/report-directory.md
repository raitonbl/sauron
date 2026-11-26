+++
title = "Report directory"
description = "The report directory: the machine output of sauron run, an overview of the run and a folder per scenario, rewritten as the run goes and holding nothing that may be secret."
weight = 5

[extra]
kind = "view"
audience = ["product-owner", "operator", "developer", "security"]
level = "overview"
view = "c2"
diagram = "c2-report-directory"
+++

The report directory is the run's machine output: what `sauron run` prints is for people, and a script reads the report's `overview.yaml`. This view shows who writes it and who reads it; the sections below give its files and folders, when they are written, which folder a run accepts and what is never written. The [Overview](@/architecture/containers/overview.md) shows it among the other containers.

{{ <diagram src="c2-report-directory" alt="The operator runs sauron run on the Sauron CLI. The CLI writes the report directory as the run goes. The operator reads overview.yaml in the report directory with a script." /> }}

The operator runs `sauron run <path> <report-dir>` on the CLI. The CLI writes the report to `<report-dir>`, its second argument, rewriting each file as the run goes. The operator, or a script, reads the run's `overview.yaml` there, and each scenario's files beside it.

| Element | Type | Role | Details |
|---|---|---|---|
| {{ <ref id="ctx.operator" /> }} | Person | Runs the command and reads the report | A script reads `overview.yaml` |
| {{ <ref id="ctr.cli" /> }} | Container | Writes the report of a run as it goes | Go; only `run` writes a report |
| {{ <ref id="ctr.report" /> }} | Container (folder) | Holds the run's overview and a folder per scenario | YAML, text, OTLP JSON Lines, ECS JSON Lines |

## The files

```text
<report-dir>/
├── overview.yaml                     RunReport
├── traces.jsonl                      the spans of no scenario's trace
├── logs.jsonl                        the log lines of no scenario's trace
└── [<book>/]<feature>/<scenario>/
    ├── overview.yaml                 ScenarioReport
    ├── bdd.txt
    ├── traces.jsonl                  the spans of the scenario's trace
    └── logs.jsonl                    the log lines of the scenario's trace
```

- **The run's `overview.yaml`** (`kind: RunReport`) holds the run's id, the CLI's version and commit, the run's status, whether it was drained, its verdict once it finished, its error, its times, the configuration without its secrets, the plugins, the totals, and every scenario in the order written with its feature file, group, folder, outcome and reason. This is what a script reads.
- **A scenario's `overview.yaml`** (`kind: ScenarioReport`) holds its name, feature file and line, tags, group, status, outcome, reason and error, its times and trace id, where it ran in the engine (branch, commit, merge request, Git event, and every workflow run it started or found), and each step with its keyword as written, its text, status, duration and error.
- **`bdd.txt`** is the scenario as written, each step that ran with its status and duration, its table or doc string and its error, then the outcome. `Setup` marks a scenario that failed or errored before any step ran, `Cleanup` one that failed or errored after its last step passed.
- **`traces.jsonl`** holds spans as OTLP JSON Lines, as a collector reads them. A scenario's file holds the spans of its trace, its plugins' among them; the run's holds the others: the command's span, discovery, parsing and the plugins' launch.
- **`logs.jsonl`** holds the log lines as on stderr, ECS JSON Lines at `log.level`. A scenario's file holds the lines that carry its trace id, the run's the others; a line logged before the run's file opens, while the application and the plugins start, is not written.

The folders follow the [units of test](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#units-of-test): a feature file's scenarios go to `<feature>/<scenario>/`, a book's to `<book>/<feature>/<scenario>/`. A folder is named after the feature file without `.feature`, and after the scenario, whose name has every run of characters other than letters, digits, `-`, `_` and `.` turned into one `-` and is cut to 100 bytes. A folder whose path is another's, letter case aside, gets `[2]`, then `[3]`, in the order written.

## Rewritten as the run goes

Every file is rewritten as the run goes, so a run that stops leaves what it reached. The run's status is `running` until the run ends, then `finished`, and its verdict is written once it finished: `failed` when a scenario did not pass, the run failed or a report file could not be written, `passed` otherwise. Where a scenario ran is written as soon as a step learns it, so a workflow run's URL is there while the step that found it still waits on it. Each line of `traces.jsonl` is written as its span ends.

A file that cannot be written fails the run, once it ran, and changes no scenario's outcome.

## Only an empty or missing folder

A `<report-dir>` that does not exist is made, with its parents. A folder that is not empty, or an empty `<report-dir>` argument, is refused before any scenario runs.

## What is never written

Nothing that may be secret is written to the report:

- no parameter, not even its name;
- the configuration without tokens, passwords or plugin settings;
- errors, and the spans' names, status, attributes, events and links, with the secrets masked as `***`;
- a span's `url.full` without its query.

The log lines are masked as on stderr: the configuration's credentials, and every plugin setting declared sensitive, read `***`.
