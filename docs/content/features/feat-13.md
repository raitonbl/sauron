+++
title = "Report directory"
description = "Every run writes a folder of files that says what ran and how it ended: one overview for the run, and a folder of evidence for each scenario."
weight = 13
slug = "report-directory"

[extra]
kind = "feature"
audience = ["product-owner", "operator", "security"]
level = "detail"
id = "FEAT-13"
theme = "Evidence"
status = "delivered"

[taxonomies]
requirements = ["REQ-F-001", "NFR-SEC-001"]
elements = ["ctx.sauron", "ctx.report"]
+++

**As an** operator, **I want** every run to leave what happened as files in one folder, **so that** a script can read the verdict and a person can see why a scenario failed.

```text
<report-dir>/
├── overview.yaml                     the run: status, verdict, totals, every scenario
├── traces.jsonl                      the spans of no scenario's trace
├── logs.jsonl                        the log lines of no scenario's trace
└── [<book>/]<feature>/<scenario>/
    ├── overview.yaml                 the scenario: outcome, error, times, every step
    ├── bdd.txt                       the scenario as written, with each step's status
    ├── traces.jsonl                  the spans of the scenario's trace
    └── logs.jsonl                    the log lines of the scenario's trace
```

{% <takeaways> %}
- Every run writes a report: `sauron run` does not start without a report directory.
- One file says whether the run passed. One folder per scenario says why it did not.
- The files are written while the run goes; run parameters are left out and the configuration's secrets are masked.
{% </takeaways> %}

## Behaviour

**You name the folder.** The report directory is the second argument of `sauron run`, and it is required. A folder that does not exist is made, with its parents. A folder that is not empty is refused before any scenario runs, so a report never mixes two runs.

**The run has one overview.** The `overview.yaml` at the root says whether the run is still `running` or `finished`, its verdict once it finished, the totals, and every scenario in the order written, with its folder, outcome and reason. It is the file a script reads; what `sauron run` prints is for people ({{ <ref id="ADR-0011" /> }}).

**Each scenario has a folder of its own** ({{ <ref id="REQ-F-001" /> }}), named after its feature file and its own name. It holds four files:

| File | What it holds |
|---|---|
| `overview.yaml` | The scenario's status, outcome, reason and error, when it waited, started and finished, where it ran in the engine, and each step with its status and duration |
| `bdd.txt` | The scenario as written, each step that ran with its status and duration, and the error under the step it stopped at |
| `traces.jsonl` | The spans of the scenario's trace, one per line |
| `logs.jsonl` | The log lines of the scenario's trace, one per line |

The two `.jsonl` files at the root hold the spans and the log lines that belong to no scenario.

**The report is written while the run goes.** Every scenario's `overview.yaml` and `bdd.txt` exist from the run's start: the overview with the status `pending`, `bdd.txt` with only the scenario's heading. Each event of the run rewrites the files it changes ({{ <ref id="DEC-019" /> }}), so a run that stops leaves what it reached. Where a scenario ran in the engine (its branch, commit, merge request and workflow runs) is on disk within a second of a step learning it, so the URL of a workflow run is there while the step that found it still waits on it.

**What may be secret is left out or masked.** No run parameter is written, not even its name. The configuration appears without its tokens, passwords and plugin settings. In errors and spans, the configuration's secrets read `***` ({{ <ref id="NFR-SEC-001" /> }}). The mask has limits, a secret shorter than six characters and credentials read from host tool files among them: {{ <ref id="THR-001" /> }} names them.

**A report that cannot be written fails the run, never a scenario.** A file that cannot be written changes no scenario's outcome; it makes the run's verdict `failed`.

{% <deep title="For engineers: how it is written"> %}
The report is written by one of the run's monitors, `reportDirectoryWriter` in `cli/internal/service/execution/report.go`. The run notifies it of each event (`RunStarted`, `ScenarioStarted`, `StepFinished`, `ScenarioFinished` and the others), one at a time, with the secrets already masked in the events' errors. It folds the event into what it knows of the scenario, then writes the files the event changed.

`traces.jsonl` and `logs.jsonl` are not written by it: it has them opened when the run or a scenario starts, and telemetry writes each span and each log line to the folder of its trace.

The full account is in the CLI README, under [Service layer](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#service-layer-internalservice). In the system context the folder is the element `ctx.report`, which `ctx.sauron` writes and the operator reads.
{% </deep> %}

{% <deep title="Exact rules: names, fields and formats"> %}
The source of truth is the CLI README, under [Report directory](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#report-directory): every field of the two overviews, the reasons of an outcome, how a folder's name is made from a scenario's name and when it is numbered, and the formats of `traces.jsonl` (OTLP JSON Lines) and `logs.jsonl` (ECS JSON Lines).

Both overviews declare `apiVersion: sauron.delfimarime.github.io/v1alpha1` and a `kind`: `RunReport` for the run's, `ScenarioReport` for a scenario's.
{% </deep> %}

## Acceptance

- Given a book, when `sauron run` ends, then the report directory holds an `overview.yaml` with `kind: RunReport`, `status: finished` and a verdict, and one folder per scenario with its `overview.yaml` and `bdd.txt`. Test: `TestRunWritesReport` in [integration-test/cli_test.go](https://github.com/Delfimarime/sauron/blob/main/integration-test/cli_test.go).
- Given a report directory that holds a file or a folder, when the run starts, then it is refused before any scenario runs. Test: `TestReportDirectoryWriterRefusesNonEmptyDir`.
- Given a report directory that does not exist, when the run starts, then it is made, with its parents. Test: `TestReportDirectoryWriterRefusesNonEmptyDir`.
- Given a run parameter, when the run ends, then no file of the report holds its name or its value. Test: `TestRunWritesReport`.
- Given a report file that cannot be written, when the run ends, then the run fails and each scenario keeps its outcome. Test: `TestReportDirectoryWriterFailureFailsTheRun`.

`TestReportDirectoryWriterRefusesNonEmptyDir` and `TestReportDirectoryWriterFailureFailsTheRun` are in [report_test.go](https://github.com/Delfimarime/sauron/blob/main/cli/internal/service/execution/report_test.go).
