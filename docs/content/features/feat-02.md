+++
title = "Run a book"
description = "Sauron runs every feature file of a book in one command, in parallel where scenarios may overlap and in order where a group says so, stops by degrees on a signal and leaves each scenario's report, traces and logs in a folder of its own."
weight = 2
slug = "run-a-book"

[extra]
kind = "feature"
audience = ["product-manager", "product-owner", "operator"]
level = "detail"
id = "FEAT-02"
acceptance = ["REQ-F-008.3", "REQ-F-009.1", "REQ-F-009.3", "REQ-F-015.1", "REQ-F-014.1", "REQ-F-016.3"]

[taxonomies]
requirements = ["REQ-F-008", "REQ-F-009", "REQ-F-014", "REQ-F-015", "REQ-F-016", "NFR-OBS-001"]
elements = ["ctr.cli", "cmp.run.main", "cmp.run.cmd", "cmp.run.discovery", "cmp.run.execution", "cmp.int.initializer", "cmp.run.telemetry", "cmp.host.logger", "ctr.report"]
+++

**As an** operator, **I want** to run every feature file of a book in one command, **so that** I get the verdict of each file and the evidence of each scenario in one report directory.

```sh
sauron run --config sauron.yaml --parameter project=group/x --parameter version=1.4.0 smoke report
```

The book `smoke` is a directory with two feature files. The first:

```gherkin
Feature: Merge request pipeline

  Scenario: Deploy waits for a manual trigger
    Given the project "group/x"
    And the branch "develop"
    When a merge request is opened into "main"
    Then a workflow should be triggered
    And the jobs should be:
      | name      | runs after      | start  | status    |
      | unit-test | lint, sonarqube | AUTO   | SUCCEEDED |
      | deploy    | unit-test       | MANUAL | WAITING   |
    And job "unit-test" log should not match "panic:"
    When a user triggers job "deploy"
    Then job "deploy" status should be SUCCEEDED
    And the workflow status should be SUCCEEDED
```

The second reads the parameters of the command and the short SHA of the commit:

{% raw %}
```gherkin
Feature: Release

  Scenario: Release publishes the version from the commit
    Given the project "{{ .Parameters.project }}"
    And a new branch matching "release/*" based on "main"
    And the npm package version is staged as "{{ .Parameters.version }}"
    When a commit is pushed
    Then job "publish" log should contain "{{ .Parameters.version }}"
    And job "publish" log should contain "{{ .Git.Commit.ShortSHA | upper }}"
```
{% endraw %}

The report has one folder per scenario, named after its feature file and its scenario:

```text
report/
├── overview.yaml
├── traces.jsonl
├── logs.jsonl
└── smoke/
    ├── merge_request/Deploy-waits-for-a-manual-trigger/
    │   ├── overview.yaml
    │   ├── bdd.txt
    │   ├── traces.jsonl
    │   └── logs.jsonl
    └── release/Release-publishes-the-version-from-the-commit/
        └── the same four files
```

{% <takeaways> %}
- A book is a directory of feature files: one command runs them all, and each file gets its own verdict.
- Scenarios in no group run in parallel, within the configured concurrency; a group runs one scenario at a time, in the order written.
- A signal stops a run by degrees, and every scenario that ran still cleans up. The report holds a folder per scenario, with its overview, its steps, its traces and its logs.
{% </takeaways> %}

## Behaviour

**A book is the feature files directly inside a directory.** `sauron run <path> <report-dir>` takes a feature file or a book. A book's subdirectories and other files are ignored, and a book with no feature file is an error. Each feature file is a unit of its own with its own verdict: it passes when every one of its scenarios passes, and the run passes when every feature file does. The command exits non-zero when a feature file did not pass, and the scenarios of every feature file of a book run: in a book of two feature files, the scenarios of both run ({{ <ref id="REQ-F-008.3" /> }}). A single feature file is the subject of {{ <ref id="FEAT-01" /> }}.

**Scenarios in no group run in parallel.** `execution.concurrency` is the number of permits of the run: 1 by default, and one per CPU when it is 0 or below. When the selected engine sets its own `concurrency`, the run's number is lowered to it. The scenarios in no group then run at most as many at once as the permits left once the groups have theirs, and never fewer than one. With a concurrency of 2 and three scenarios in no group, at most two run at once ({{ <ref id="REQ-F-009.1" /> }}). While a scenario waits for a permit it shows `Waiting`. No order is guaranteed, and the scenarios of one feature file may overlap, so a scenario may not assume an order or share what another leaves behind. Each row of a Scenario Outline is a scenario of its own.

**A group runs one scenario at a time.** A scenario tagged `@sauron_group_<name>`, on its Feature, a Rule, the Scenario or Outline, or an Examples table, belongs to the group `<name>`. A group's scenarios run one after another in the order written, across the feature files of the run taken in path order, and the group holds one permit for its whole life. When two scenarios of the group `release` are in two feature files, the one written first, in the file that comes first by path, finishes before the other starts ({{ <ref id="REQ-F-009.3" /> }}). The permits are asked for first come, first served: the groups first, in the order of their names, then the scenarios in no group. A scenario in two different groups is an error, and so is a group name with a `,`, a `~` or a `&&`: `run` fails before any scenario runs.

**You watch the run on the error output.** `--progress auto|live|append|none` chooses how. `live` redraws a table of the scenarios in place, `append` writes the table once and then a row only when a scenario's status changes, with a footer every 60 seconds while nothing else is written, and `none` writes nothing. `auto`, the default, is `live` when the error output is a terminal, the variable `CI` is not set and `TERM` is not `dumb`, and `append` otherwise. At the end the output, which never has colour, holds the table of every scenario that finished, in the order written, then, when a scenario failed, `Failures:` with each failed scenario, then the totals and `Report: <report-dir>`.

**A signal stops the run by degrees.** The first SIGINT drains the run: no further scenario starts, the scenarios that are waiting or not yet started are skipped with the reason drained, and the running ones finish their steps and clean up. With one scenario running and two waiting, one Ctrl-C skips the two and lets the one finish ({{ <ref id="REQ-F-015.1" /> }}). A second SIGINT, or a SIGTERM at any time, cancels the run: scenarios that have not started are skipped, and the step running in each scenario fails, which still runs its cleanup. A third SIGINT kills the process. Only a run's scenarios drain: a first SIGINT during `validate` or `vocabulary`, or while `run` starts and configures its plugins or stops, cancels the command.

**The report directory is the evidence.** It is made, with its parents, when it does not exist, and refused, before anything runs, when it is not empty. The files are rewritten as the run goes, so a run that stops leaves what it reached. The run's `overview.yaml` is the file a script reads: its `kind` is `RunReport`, its `status` is `running` until the run ends and then `finished`, and its `verdict` is `failed` or `passed` ({{ <ref id="REQ-F-014.1" /> }}). Each scenario has a folder, `<report-dir>/<book>/<feature>/<scenario>/`, with its own `overview.yaml` (kind `ScenarioReport`: its outcome, its steps and where it ran in the engine) and its `bdd.txt` (the scenario as written, each step with its status and duration). The folder's name is the feature file's without `.feature` and the scenario's with every run of characters other than letters, digits, `-`, `_` and `.` turned into one `-`.

**Each scenario is traced.** `run` records one trace per scenario: a span `scenario <name>` with a span `step <text>` for each step, none nested in another, and the HTTP requests and gRPC calls of a step under it. The scenario's overview holds its trace id. Every span is written to a `traces.jsonl`, as OTLP JSON Lines, in the folder of the scenario whose trace it carries; the run's own `traces.jsonl` holds the others, such as the command's span and the discovery and parsing of the files. With `OTEL_TRACES_EXPORTER=console` the spans are also written to the error output. Sauron exports no span over the network, and `validate` and `vocabulary` record none.

**Logs are structured, and so are the plugins'.** Every log line Sauron writes on the error output is one ECS JSON object with `service.name` and `service.version`; the standard output stays for the command's output ({{ <ref id="NFR-OBS-001" /> }}). `run` also writes the lines, at `log.level`, to the `logs.jsonl` files: a line with a `trace.id` to its scenario's folder, any other to the run's. The lines a plugin writes with `extension.Logger` come back with Sauron's own, so those written while a scenario runs are in that scenario's `logs.jsonl`; the lines of the plugin's start-up reach only the error output, and once the plugin serves, any other write to its error output is lost. Each scenario's folder holds the spans and the log lines of its own trace ({{ <ref id="REQ-F-016.3" /> }}). In the logs and the spans, the credentials of the configuration and the values of sensitive plugin settings read `***` ({{ <ref id="NFR-SEC-001" /> }}).

{% <deep title="Exact rules: flags, keys and defaults"> %}
The source of truth is the CLI README:

- [Commands and flags](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#commands-and-flags): the arguments and flags of `run`, `--progress`, what the command prints and the signals.
- [Units of test](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#units-of-test): a book, a feature file, how many scenarios run at once and how a group runs.
- [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration): `execution` (`concurrency`, `scenario_timeout`) and `engines` (an engine's `concurrency`).
- [Report directory](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#report-directory): every file of the report, the folder names and what is never written.
- [Telemetry](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#telemetry): the logs, what is masked, the traces and the spans.
{% </deep> %}

{% <deep title="For engineers: where a book runs"> %}
The {{ <ref id="cmp.run.discovery" /> }} resolves the path into its feature files and parses each, recording each scenario's group. The {{ <ref id="cmp.run.execution" /> }} plans one suite for the scenarios in no group and one per group, admits whole suites by permits, groups first, and runs each on godog; it notifies a `Monitor` of the events of the run and writes the {{ <ref id="ctr.report" /> }}. The {{ <ref id="cmp.run.main" /> }} turns the signals into a drain and a cancel for the {{ <ref id="ctr.cli" /> }}, and the {{ <ref id="cmp.run.cmd" /> }} drains a run only while its use case runs and cancels the command at any other time; the commands also print the progress and the final table. The {{ <ref id="cmp.int.initializer" /> }} runs each scenario's cleanup, whatever its outcome. {{ <ref id="cmp.run.telemetry" /> }} records the spans and routes them and the log lines to the files of the scenario whose trace id they carry, and the {{ <ref id="cmp.host.logger" /> }} brings a plugin's log lines into Sauron's logger. The pipeline is on [Running a book](@/architecture/containers/sauron-cli/running-a-book.md), and the signals are on [Drain and cancel](@/architecture/containers/sauron-cli/drain-and-cancel.md). Admission per suite, groups first, is {{ <ref id="ADR-0010" /> }}; one trace per scenario is {{ <ref id="ADR-0013" /> }}; and the escalation of drain, cancel and kill is {{ <ref id="ADR-0016" /> }}.
{% </deep> %}
