+++
title = "Reading the report"
description = "Where a run leaves the outcome of each scenario: a folder per scenario, the files in it, and the one file a script reads."
weight = 6

[extra]
kind = "narrative"
audience = ["operator", "developer"]
level = "detail"
+++

`sauron run` writes everything it knows about a run into a folder. What it prints is for people; the folder is for a script, and for you when a scenario did not pass and you want to know where it stopped.

{% <takeaways> %}
- A script reads the run's `overview.yaml`: its verdict and every scenario's outcome.
- Each scenario has a folder with its own `overview.yaml`, `bdd.txt`, `traces.jsonl` and `logs.jsonl`.
- Nothing that may be secret is written, and a run that stops leaves what it reached.
{% </takeaways> %}

## What you need

A run, and a report folder that does not exist yet. The report folder is the second argument:

```sh
sauron run --config sauron.yaml --parameter project=group/x --parameter version=1.4.0 smoke report
```

A folder that does not exist is made, with its parents. A folder that is not empty, or an empty argument, is refused before anything runs, so each run needs a folder of its own.

## What the folder holds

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

A feature file's scenarios go to `<feature>/<scenario>/`, and a book's to `<book>/<feature>/<scenario>/`. The folder is named after the feature file without `.feature`, and after the scenario with every run of characters other than letters, digits, `-`, `_` and `.` turned into one `-`. When two scenarios give the same folder, letter case aside, the later ones get `[2]`, then `[3]`, in the order written.

## Finding a scenario's outcome

1. Open the run's `overview.yaml`. It starts with `apiVersion: sauron.delfimarime.github.io/v1alpha1` and `kind: RunReport`. Its `status` is `running` until the run ends, then `finished`, and its `verdict` is written once it has: `failed` when a scenario did not pass, the run failed or a report file could not be written, `passed` otherwise.
2. In the same file, find the scenario in the list of every scenario, in the order written. Each has its feature file and line, group, folder, outcome and reason.
3. Open that folder. `bdd.txt` shows the scenario as written, each step that ran with its status and duration, then its table or doc string and its error, then the outcome. `Setup` marks a scenario that failed or errored before any step ran, and `Cleanup` one that failed or errored after its last step passed.
4. For more, read the scenario's `overview.yaml` (`kind: ScenarioReport`): its steps, its trace id and where it ran in the engine: the branch and the commit, the merge request with its id and URL, and every workflow run it started or found, each with its id and URL.

## Traces and logs

A scenario's `traces.jsonl` holds the spans of its trace, its plugins' among them, as OTLP JSON Lines, one span per line. Its `logs.jsonl` holds the log lines that carry its trace id, as on the error output. The files at the root hold the rest: the command's own spans and the lines of no scenario. [Logs and traces](@/use/telemetry.md) says what they hold.

## What you get

Because every file is rewritten as the run goes, a run that stops, or fails as a whole, leaves what it reached. A file that cannot be written fails the run, once it ran, and changes no scenario's outcome. Times are UTC.

Nothing that may be secret is written: no parameter, not even its name; the configuration without tokens, passwords or plugin settings; and errors, log lines and spans with the secrets masked as `***`.

The [Report directory](@/architecture/containers/report-directory.md) page shows who writes the folder and who reads it.

{% <deep title="Exact rules"> %}
The CLI README holds every field and rule: [Report directory](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#report-directory), and, for what is masked, [Telemetry](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#telemetry). The files and the units of test are in [Units of test](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#units-of-test).
{% </deep> %}
