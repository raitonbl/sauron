+++
title = "Features"
description = "The five capabilities Sauron offers its users, each with its user story, an example, its behaviour and the criteria it is accepted by."
weight = 3
aliases = ["features/run-a-feature/", "features/run-a-book/", "features/validate/", "features/vocabulary/", "features/extend-with-plugins/"]

[extra]
kind = "feature"
audience = ["product-manager", "product-owner", "operator", "plugin-author"]
level = "detail"

[[extra.records]]
id = "FEAT-01"
acceptance = ["REQ-F-008.1", "REQ-F-008.2", "REQ-F-001.1", "REQ-F-013.5", "REQ-F-014.4"]
requirements = ["REQ-F-001", "REQ-F-002", "REQ-F-003", "REQ-F-004", "REQ-F-005", "REQ-F-006", "REQ-F-008", "REQ-F-010", "REQ-F-013", "REQ-F-014", "NFR-REL-001"]
elements = ["ctr.cli", "cmp.run.cmd", "cmp.run.discovery", "cmp.run.execution", "cmp.int.initializer", "ctr.report"]

[[extra.records]]
id = "FEAT-02"
acceptance = ["REQ-F-008.3", "REQ-F-009.1", "REQ-F-009.2", "REQ-F-015.1", "REQ-F-014.1", "REQ-F-016.3"]
requirements = ["REQ-F-008", "REQ-F-009", "REQ-F-014", "REQ-F-015", "REQ-F-016", "NFR-OBS-001"]
elements = ["ctr.cli", "cmp.run.main", "cmp.run.cmd", "cmp.run.discovery", "cmp.run.execution", "cmp.int.initializer", "cmp.run.telemetry", "cmp.host.logger", "ctr.report"]

[[extra.records]]
id = "FEAT-03"
acceptance = ["REQ-F-011.1", "REQ-F-011.2", "REQ-F-011.3", "REQ-F-011.5"]
requirements = ["REQ-F-011"]
elements = ["ctr.cli", "cmp.run.cmd", "cmp.run.usecase", "cmp.run.discovery", "cmp.int.catalog", "cmp.host.registry", "ctr.plugin"]

[[extra.records]]
id = "FEAT-04"
acceptance = ["REQ-F-012.1", "REQ-F-012.2", "REQ-F-012.4", "REQ-F-012.5", "REQ-F-012.6", "REQ-F-012.7"]
requirements = ["REQ-F-012"]
elements = ["ctr.cli", "cmp.run.cmd", "cmp.run.usecase", "cmp.int.vocabulary", "cmp.int.catalog", "cmp.host.registry", "ctr.webapp", "ctr.plugin"]

[[extra.records]]
id = "FEAT-05"
acceptance = ["REQ-F-007.1", "REQ-F-007.3", "REQ-F-007.4", "REQ-F-007.5", "REQ-F-007.6"]
requirements = ["REQ-F-007", "NFR-PRF-001", "NFR-MNT-001"]
elements = ["ctr.plugin", "cmp.host.registry", "cmp.host.launcher", "cmp.host.client", "cmp.int.catalog", "cmp.sdk.extension", "cmp.sdk.protocol", "cmp.sdk.api"]
+++

Sauron offers its users five features. Each section below is one feature: its user story, an example, how it behaves and the acceptance criteria of the requirements it satisfies.

## Run a feature {#feat-01}

Sauron runs the scenarios of one feature file against the repository and engine the configuration names, cleans up after each scenario and gives the file one verdict.

**As an** operator, **I want** to run the scenarios of one feature file against the repository and engine my configuration names, **so that** I know whether my CI behaves as the scenarios say.

```sh
sauron run --config sauron.yaml --parameter base=<server URL> download.feature <report-dir>
```

{% raw %}
```gherkin
Feature: Download

  Scenario: A downloaded archive matches its checksum file and holds the release
    When the file "{{ .Parameters.base }}/app.zip" is downloaded as "app"
    Then file "app" should match the checksum file "{{ .Parameters.base }}/SHA256SUMS"
    And archive "app" should contain "bin/app"
    And archive "app" should not contain ".env"
    And archive "app" should contain exactly:
      | entry   |
      | bin/*   |
      | VERSION |
    And archive "app" entry "VERSION" should match "^\d+\.\d+\.\d+\n$"
    When archive "app" entry "VERSION" is saved as "version"
    Then the file "{{ .Parameters.base }}/app.zip" downloaded as "release" should contain:
      | entry   |
      | bin/app |
    And archive "release" entry "VERSION" should contain "{{ .Values.version }}"
```
{% endraw %}

The integration tests run this scenario against a local server that serves `app.zip` and `SHA256SUMS`; the server's address is the parameter `base`.

{% <devlab.callout type="tip" title="Takeaways"> %}
- One command, two arguments: the feature file and a report directory.
- The scenario says what to do and what to expect; the configuration says on which Git host and engine.
- The feature file passes when every one of its scenarios passes, and the command exits with status 1 when it does not.
{% </devlab.callout> %}

### Behaviour

**You give a feature file and a report directory.** `sauron run <path> <report-dir>` takes both, and both are required. A file must end in `.feature`; any other file is an error. A directory is read as a book. The report directory is made when it does not exist and refused, before anything runs, when it is not empty.

**The configuration says where.** It names exactly one repository, of kind `gitlab` or `github`, and the engines, each either the repository's own CI or Argo Workflows. The scenarios of a command run on one engine: the one `--engine` names, else the one marked `default: true`, else the repository's own CI. A scenario never names its Git host or its engine. `run` needs the repository's token, from the configuration, `--repository-token` or `SAURON_REPOSITORY_TOKEN`, and fails without it.

**A run has parameters.** `--parameter name=value`, repeatable, gives the run its own values, which a scenario reads as {% raw %}`{{ .Parameters.<name> }}`{% endraw %}. They are never in the configuration file.

**Every step is a sentence.** Sauron reads the feature file before anything runs, then binds each step to a sentence of its vocabulary: [The vocabulary](@/use/language-reference.md) lists them for each repository and engine. A step that no sentence matches errors its scenario as not implemented. A value is checked against the type of its placeholder before the step acts, and a value the type refuses fails the step, naming the placeholder. A dynamic value such as {% raw %}`{{ .Values.version }}`{% endraw %} is filled when its step runs, and a missing one fails the step.

**A scenario has a time limit.** A sentence that waits, for a workflow or a job, waits up to `execution.scenario_timeout`, 30 minutes by default. A scenario that runs out of time still cleans up.

**Scenarios do not wait for each other.** The scenarios of a feature file that are in no group may overlap and no order is guaranteed, so one may not rely on what another leaves behind. Each row of a Scenario Outline is a scenario of its own.

**Each scenario cleans up.** Passed or failed, timed out or interrupted, the branches the scenario created are deleted, and its unfinished pipelines, workflow runs and Argo workflows are cancelled or stopped. The merge requests it opened are closed unless `execution.post_execution_cleanup.enabled` is `false`. A commit on an existing branch is never undone.

**The file gets one verdict.** While the run goes, the error output carries one plain line when it starts and one for each scenario that finishes, with its outcome in capitals. At the end the output holds the totals line, with the passed and failed counts, then `Report: <report-dir>`. The feature file passes when every one of its scenarios passes, and the command exits with status 1 when it does not ([Exit status](@/use/commands.md#exit-status)). What is printed is for people; a script reads the report's `overview.yaml`.

**Each scenario leaves its evidence.** Its report is in a folder of its own, `<report-dir>/<feature>/<scenario>/` ({{ <ref id="REQ-F-014.2" /> }}). No parameter is written to the report, and the configuration's credentials and the values of sensitive plugin settings read `***` in it ({{ <ref id="NFR-SEC-001" /> }}).

{% <devlab.details summary="Exact rules: flags, keys and defaults"> %}
The rules are on these pages:

- [Commands and flags](@/use/commands.md#commands-and-flags): the arguments and flags of `run`, what it prints, and its signals.
- [Units of test](@/use/writing-scenarios.md#units-of-test): what a feature file is and how its scenarios run.
- [Configuration](@/use/configuration.md#configuration): the repository, the engines, which engine runs, `execution` and the parameters.
- [The language](@/use/writing-scenarios.md#the-language): timing, quoting, typed values, dynamic values and the Git-only sentences.
- [Report directory](@/use/report-and-telemetry.md#report-directory): every file of the report.
{% </devlab.details> %}

{% <devlab.details summary="For engineers: where a run happens"> %}
The run is the `Runner` of `cli/internal/service/runner`. It discovers the feature file, parses it before anything runs, plans its suites and runs them on the scenario runner. The integration's initializer binds each scenario's steps to the sentences. The closed vocabulary behind the sentences is {{ <ref id="ADR-0001" /> }}, the configuration's ownership of where and how a run happens is {{ <ref id="ADR-0003" /> }}, and the report directory as the machine contract is {{ <ref id="ADR-0011" /> }}.
{% </devlab.details> %}

### Acceptance {#feat-01-acceptance}

## Run a book {#feat-02}

Sauron runs every feature file of a book in one command, in parallel where scenarios may overlap and in order where a group says so, stops by degrees on a signal and leaves each scenario's report, traces and logs in a folder of its own.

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

{% <devlab.callout type="tip" title="Takeaways"> %}
- A book is a directory of feature files: one command runs them all, and each file gets its own verdict.
- Scenarios in no group run in parallel, within the concurrency you give `run`; a group runs one scenario at a time, in the order written.
- A signal stops a run by degrees, and every scenario that ran still cleans up. The report holds a folder per scenario, with its overview, its steps, its traces and its logs.
{% </devlab.callout> %}

### Behaviour

**A book is the feature files directly inside a directory.** `sauron run <path> <report-dir>` takes a feature file or a book. A book's subdirectories and other files are ignored, and a book with no feature file is an error. Each feature file is a unit of its own with its own verdict: it passes when every one of its scenarios passes, and the run passes when every feature file does. The command exits non-zero when a feature file did not pass, and the scenarios of every feature file of a book run: in a book of two feature files, the scenarios of both run ({{ <ref id="REQ-F-008.3" /> }}). A single feature file is the subject of {{ <ref id="FEAT-01" /> }}.

**Scenarios in no group run in parallel.** `run --concurrency <n>` is the number of slots of the run, N: 1 by default, at least 1 and at most the machine's logical CPUs; an execution made in the web app gives its own. No configuration key sets it. Each scenario takes one of the N slots when it starts and gives it back when it ends, so at most N run at once. With a concurrency of 2 and three scenarios in no group, at most two run at once ({{ <ref id="REQ-F-009.1" /> }}). While a scenario waits for a slot it shows `WAITING`. No order is guaranteed, and the scenarios of one feature file may overlap, so a scenario may not assume an order or share what another leaves behind. Each row of a Scenario Outline is a scenario of its own.

**A group runs one scenario at a time.** A scenario tagged `@sauron_group_<name>`, on its Feature, a Rule, the Scenario or Outline, or an Examples table, belongs to the group `<name>`. A group's scenarios run one after another in the order written, across the feature files of the run taken in path order, and the group takes one of the run's N slots for each scenario while it runs. When two scenarios of the group `release` are in two feature files, the one written first, in the file that comes first by path, finishes before the other starts ({{ <ref id="REQ-F-009.2" /> }}). The groups and the scenarios in no group draw on the same N slots. A scenario in two different groups is an error, and so is a group name with a `,`, a `~` or a `&&`: `run` fails before any scenario runs.

**You watch the run on the error output.** It carries one plain line, with no colour and no table: one when the run starts, one for each scenario that finishes, with its outcome, name, location, how many have finished out of how many there are and how long it took, and one when the run starts draining and when it is cancelled. After `--refresh` of silence (1 minute by default, greater than zero) a line of the same form says how the run is doing, so a long wait never leaves the log silent. At the end the output holds the totals line, `sauron: <STATE>  <passed> passed, <failed> failed  <duration>`, where the state is `PASSED`, `FAILED`, `ERRORED` or `CANCELLED`, then `Report: <report-dir>`. The lines are in [Commands and flags](@/use/commands.md#commands-and-flags).

**A signal stops the run by degrees.** The first SIGINT drains the run: no further scenario starts, the scenarios that are waiting or not yet started are skipped with the reason drained, and the running ones finish their steps and clean up. With one scenario running and two waiting, one Ctrl-C skips the two and lets the one finish ({{ <ref id="REQ-F-015.1" /> }}). A SIGTERM, or a second SIGINT, cancels the run: scenarios that have not started are skipped, and the step running in each scenario fails, which still runs its cleanup. The next signal ends the process. A run ended by any signal exits with status 130, even when every scenario that finished passed ([Signals](@/use/commands.md#signals)). Only a run's scenarios drain: a first signal during `validate` or a vocabulary command, or while `run` starts and configures its plugins or stops, cancels the command, and the second ends the process.

**The report directory is the evidence.** It is made, with its parents, when it does not exist, and refused, before anything runs, when it is not empty. The files are rewritten as the run goes, so a run that stops leaves what it reached. The run's `overview.yaml` is the file a script reads: its `kind` is `RunReport`, its `status` is `running` until the run ends and then `finished`, and its `verdict` is `failed` or `passed` ({{ <ref id="REQ-F-014.1" /> }}). Each scenario has a folder, `<report-dir>/<book>/<feature>/<scenario>/`, with its own `overview.yaml` (kind `ScenarioReport`: its outcome, its steps and where it ran in the engine) and its `bdd.txt` (the scenario as written, each step with its status and duration). The folder's name is the feature file's without `.feature` and the scenario's with every run of characters other than letters, digits, `-`, `_` and `.` turned into one `-`.

**Each scenario is traced.** `run` records one trace per scenario: a span `scenario <name>` with a span `step <text>` for each step, none nested in another, and the HTTP requests and gRPC calls of a step under it. The scenario's overview holds its trace id. Every span is written to a `traces.jsonl`, as OTLP JSON Lines, in the folder of the scenario whose trace it carries; the run's own `traces.jsonl` holds the others, such as the command's span and the discovery and parsing of the files. With `OTEL_TRACES_EXPORTER=console` the spans are also written to the error output. Sauron exports no span over the network, and `validate` and the vocabulary commands record none.

**Logs are structured, and so are the plugins'.** Every log line Sauron writes on the error output is one ECS JSON object with `service.name` and `service.version`; the standard output stays for the command's output ({{ <ref id="NFR-OBS-001" /> }}). `run` also writes the lines, at `log.level`, to the `logs.jsonl` files: a line with a `trace.id` to its scenario's folder, any other to the run's. The lines a plugin writes with `extension.Logger` come back with Sauron's own, so those written while a scenario runs are in that scenario's `logs.jsonl`; the lines of the plugin's start-up reach only the error output, and once the plugin serves, any other write to its error output is lost. Each scenario's folder holds the spans and the log lines of its own trace ({{ <ref id="REQ-F-016.3" /> }}). In the logs and the spans, the credentials of the configuration and the values of sensitive plugin settings read `***` ({{ <ref id="NFR-SEC-001" /> }}).

{% <devlab.details summary="Exact rules: flags, keys and defaults"> %}
The rules are on these pages:

- [Commands and flags](@/use/commands.md#commands-and-flags): the arguments and flags of `run`, `--refresh` and `--concurrency`, what the command prints, its exit status and the signals.
- [Units of test](@/use/writing-scenarios.md#units-of-test): a book, a feature file, how many scenarios run at once and how a group runs.
- [Configuration](@/use/configuration.md#configuration): `execution` (`scenario_timeout`) and `engines`.
- [Report directory](@/use/report-and-telemetry.md#report-directory): every file of the report, the folder names and what is never written.
- [Telemetry](@/use/report-and-telemetry.md#telemetry): the logs, what is masked, the traces and the spans.
{% </devlab.details> %}

{% <devlab.details summary="For engineers: where a book runs"> %}
The {{ <ref id="cmp.run.discovery" /> }} resolves the path into its feature files and parses each, recording each scenario's group. The {{ <ref id="cmp.run.execution" /> }} plans one suite for the scenarios in no group and one per group, starts the suites together, runs each scenario on the scenario runner once it holds one of the run's N slots, publishes the events of the run to the command and writes the {{ <ref id="ctr.report" /> }}. The {{ <ref id="cmp.run.main" /> }} turns the signals into a drain and a cancel for the {{ <ref id="ctr.cli" /> }}, and the {{ <ref id="cmp.run.cmd" /> }} drains a run only while its use case runs and cancels the command at any other time; `run` also prints its lines. The {{ <ref id="cmp.int.initializer" /> }} runs each scenario's cleanup, whatever its outcome. {{ <ref id="cmp.run.telemetry" /> }} records the spans and routes them and the log lines to the files of the scenario whose trace id they carry, and the {{ <ref id="cmp.host.logger" /> }} brings a plugin's log lines into Sauron's logger. The pipeline is on [Running a book](@/architecture/containers/sauron-cli/running-a-collection.md), and the signals are on [Drain and cancel](@/architecture/containers/sauron-cli/drain-and-cancel.md). How the scenarios share the run's slots is {{ <ref id="ADR-0010" /> }}; one trace per scenario is {{ <ref id="ADR-0013" /> }}; and the escalation of drain, cancel and kill is {{ <ref id="ADR-0016" /> }}.
{% </devlab.details> %}

### Acceptance {#feat-02-acceptance}

## Validate {#feat-03}

Sauron checks the feature files of a feature file or a book before anything runs, with no credentials, and gives one verdict, so a mistake is found before it reaches the Git host or the engine.

**As an** operator, **I want** to check a feature file or a book before I run it, **so that** a mistake in a scenario is found without touching the Git host or the engine, and without a token.

```sh
sauron validate --config sauron.yaml download.feature
```

A step the configuration's types refuse is reported with the message the step would fail with when it runs:

```text
validate: line 2: scenario "y": "deploy to \"Prod\"": {environment} "Prod": does not match ^[a-z]+$
```

This is the message for a custom type `environment` whose pattern is `^[a-z]+$`. A step with a Git-only sentence is reported too when the engine is not the repository's own CI:

{% raw %}
```gherkin
Scenario: The pipeline starts
  Then a workflow should be triggered
```
{% endraw %}

When every feature file is valid, the command prints `OK`. Otherwise it prints `INVALID`, then one line for each problem, with the file, the line, the problem's type and its reason:

```text
INVALID
merge_request.feature:3 UNDEFINED-STEP no sentence matches "something nobody defined"
```

{% <devlab.callout type="tip" title="Takeaways"> %}
- One verdict, `OK` or `INVALID`, with a line for each problem, before anything runs.
- No Git host and no engine are called, and no token is needed.
- The command exits non-zero when a file is invalid.
{% </devlab.callout> %}

### Behaviour

**You give a feature file or a book.** `sauron validate <path>` takes one path, a feature file or a book, and checks every feature file of it. A second path is refused and the command exits non-zero ({{ <ref id="REQ-F-011.6" /> }}). The flags `--config`, `--set` and `--engine` apply as for `run`; the repository's flags and `--parameter` are rejected as unknown, since nothing is sent to the Git host.

**One verdict, and a line for each problem.** The command prints `OK` when every feature file is valid. When one is not, it prints `INVALID` and one line for each problem, `<file>:<line> <TYPE> <reason>`, such as `SYNTAX` for a file that does not parse. The command exits zero on `OK` and non-zero on `INVALID` ({{ <ref id="REQ-F-011.1" /> }}, {{ <ref id="REQ-F-011.2" /> }}).

**No credentials are needed.** The repository may have no token, and the files are checked all the same ({{ <ref id="REQ-F-011.3" /> }}). Nothing is called on the Git host or the engine.

**It reports what `run` would trip on.** Besides a file that does not parse, it reports each Git-only step when the engine, the default one or the one `--engine` names, is not the repository's own CI, so the step `a workflow should be triggered` is reported when the default engine is Argo Workflows ({{ <ref id="REQ-F-011.4" /> }}). With GitHub's own CI it reports each step `the workflow is started on the merge request`, which GitHub cannot carry out. It also reports each literal value its placeholder's type refuses, whatever the type, built-in or custom, in Sauron's sentences or a plugin's ({{ <ref id="REQ-F-011.5" /> }}). A value that holds a dynamic value is not checked, and a step that no sentence matches is reported as `UNDEFINED-STEP`.

**Plugins are launched.** To read a plugin's sentences and the schema of its settings, the command starts every declared plugin, so its binary must be there. It checks the settings against the schema as `run` does, but a required sensitive setting may be absent. A plugin that does not start, whose sentence names a type the configuration does not define, or whose settings the schema refuses, fails the command.

**Secrets are masked.** Each file's path and error are masked as the error output is, so a secret in a step or in a folder name reads `***`.

{% <devlab.details summary="Exact rules"> %}
The rules are on these pages:

- [Commands and flags](@/use/commands.md#commands-and-flags): the arguments and flags of `validate`, what it reports and its exit status.
- [Units of test](@/use/writing-scenarios.md#units-of-test): what a feature file and a book are.
- [The language](@/use/writing-scenarios.md#the-language): the Git-only sentences, typed values and custom placeholders.
- [Configuration](@/use/configuration.md#configuration): the repository, the engines, `plugins` and `types`.
{% </devlab.details> %}

{% <devlab.details summary="For engineers: where a check happens"> %}
The {{ <ref id="cmp.run.cmd" /> }} runs `validate` and prints each file's verdict. The validate use case of the {{ <ref id="cmp.run.usecase" /> }} resolves and parses the feature files with the same discovery and parser as `run`, the {{ <ref id="cmp.run.discovery" /> }}, and passes every step to the {{ <ref id="cmp.int.catalog" /> }} (`SentenceCatalog.Check`), which reports a sentence the engine cannot carry out and a literal value its type refuses, without running the step. The {{ <ref id="cmp.host.registry" /> }} launches the plugins with the application and checks their settings against their schemas, without configuring them. The versioned, strictly decoded configuration, and the commands that declare which credentials they need, are {{ <ref id="ADR-0021" /> }}.
{% </devlab.details> %}

### Acceptance {#feat-03-acceptance}

## Vocabulary {#feat-04}

Sauron lists every sentence, placeholder type and dynamic value a scenario can use with the configured repository, engine and plugins, as a document for tools or on the pages of the web app.

**As an** operator, **I want** to see every sentence my scenarios can use with my repository, engine and plugins, **so that** I write a scenario with the words Sauron knows, offline or behind a firewall too.

```sh
sauron show vocabulary --config sauron.yaml --engine ci --format yaml
```

The command prints the vocabulary document, and the Vocabulary page of the web app shows the same. The document lists each sentence with its example, such as this entry of the document for GitLab with its own CI:

```yaml
- keyword: Then
  text: a workflow should be triggered
  description: Waits until the engine has started a workflow on the scenario's last Git event, a push or a merge request, up to the scenario timeout. Git engines only, the repository's own CI.
  example: a workflow should be triggered
  source: core
  parameters: []
```

{% <devlab.callout type="tip" title="Takeaways"> %}
- Every sentence is listed with its example, for the repository and engine you configured.
- A document for tools, `json` (the default) or `yaml`, and the same on the pages of the web app, which load nothing from another host.
- The vocabulary commands need no credentials and call no Git host or engine, but they need an engine: `--engine` or the configuration's default one.
{% </devlab.callout> %}

### Behaviour

**It lists what you can write.** The vocabulary holds the sentences usable with the configured repository and engine, with every declared plugin's sentences added, every built-in placeholder type, used or not, together with the configuration's custom types, and every field a dynamic value may read. Every one of Sauron's own sentences is listed with its example ({{ <ref id="REQ-F-012.1" /> }}).

**The engine decides which sentences.** The vocabulary commands need an engine, from `--engine` or the configuration's default one, and fail when they have none. With an Argo Workflows engine the Git-only sentences are not listed ({{ <ref id="REQ-F-012.2" /> }}), and with GitHub's own CI `the workflow is started on the merge request` is not ({{ <ref id="REQ-F-012.7" /> }}).

**No credentials are needed.** The vocabulary commands call no Git host and no engine, and a repository with no token loads all the same ({{ <ref id="REQ-F-012.3" /> }}). They launch the plugins to read their sentences only: they neither check their settings nor send them.

**`--format` chooses the output.** The default is `json`; `yaml` is the other. `show vocabulary` writes the vocabulary document to the standard output; `export vocabulary` writes it to the path you give, or to the standard output when you give none ({{ <ref id="REQ-F-012.4" /> }}). An unknown format is an error before anything starts.

**The web app shows it too.** Its Vocabulary page lists the sentences, and its Types page the placeholder types and the dynamic values. Each offers the document for download, as JSON or YAML. The pages load nothing from another host ({{ <ref id="REQ-F-012.5" /> }}).

**The web app is served by `sauron`.** With no command, `sauron` starts the web app on the loopback address and a free port, prints `http://127.0.0.1:<port>/?token=<token>` and serves the pages there until a signal ({{ <ref id="REQ-F-012.6" /> }}). [The web app](@/use/commands.md#the-web-app) says who may open it.

{% <devlab.details summary="Exact rules"> %}
The rules are on these pages:

- [The vocabulary](@/use/commands.md#the-vocabulary): what it holds and its outputs.
- [The web app](@/use/commands.md#the-web-app): how it starts, who may open it and its pages.
- [The vocabulary document](@/use/language-reference.md#the-vocabulary-document): every key of the document and its order.
- [Commands and flags](@/use/commands.md#commands-and-flags): the flags of `show vocabulary` and `export vocabulary`.
{% </devlab.details> %}

{% <devlab.details summary="For engineers: where the vocabulary comes from"> %}
Every built-in sentence is declared once in the {{ <ref id="cmp.int.vocabulary" /> }}, and the {{ <ref id="cmp.int.catalog" /> }} serves the vocabulary the same sentences that `run` binds (`SentenceCatalog.Definitions`), a plugin's read from the {{ <ref id="cmp.host.registry" /> }}, which launches the plugins and reads their sentences only. The vocabulary use case of the {{ <ref id="cmp.run.usecase" /> }} builds the vocabulary document, and the {{ <ref id="cmp.run.cmd" /> }} writes the document to a file or the standard output. The {{ <ref id="ctr.webapp" /> }} reads the same document and draws it on its Vocabulary pages. The vocabulary as a versioned document is {{ <ref id="ADR-0018" /> }}.
{% </devlab.details> %}

### Acceptance {#feat-04-acceptance}

## Extend with plugins {#feat-05}

Where the configuration declares a plugin, Sauron adds the plugin's sentences to the vocabulary, calls the plugin when a step matches one, and configures it for a run only once its settings pass the schema it declares.

**As a** plugin author, **I want** to add sentences to Sauron's language with a binary I build with the plugin SDK, **so that** a scenario can check an external system that a CI workflow acted on.

The operator declares the plugin in the configuration, with the settings it takes:

```yaml
apiVersion: sauron.raitonbl.github.io/v1alpha1
kind: Configuration
spec:
  plugins:
    greeter:
      file: greeter
      settings:
        salutation: Good morning
```

A scenario then uses the plugin's sentence, which checks that a greeting starts with the configured salutation:

```gherkin
Feature: Greetings

  Scenario: A greeting is polite
    Then the greeting "Good morning, Ada" should be polite
```

The plugin is [A minimal plugin](@/use/extend/building-a-plugin.md#a-minimal-plugin): one sentence and one required setting, `salutation`.

{% <devlab.callout type="tip" title="Takeaways"> %}
- A plugin is a binary you declare by name in the configuration; its sentences join the vocabulary.
- Its settings are checked against the schema it declares, before any scenario runs.
- A plugin checks; it does not act.
{% </devlab.callout> %}

### Behaviour

**A plugin is declared by name.** `plugins.<name>` in the configuration holds the plugin's `file`, absolute or relative to `<home>/plugin/`, and its optional `settings`. The file must exist and be executable, or every command that launches the plugins fails, naming the plugin. The environment cannot declare a plugin.

**Its sentences join the vocabulary.** `run`, `validate`, `show vocabulary` and `export vocabulary` launch every declared plugin and read its sentences, each with the description and the example the plugin gives it. A plugin's sentence is listed with the keyword `Then` and the plugin's name as its source ({{ <ref id="REQ-F-007.1" /> }}). `version` launches none.

**A matching step calls the plugin.** The step's values are checked against the types of their placeholders, dynamic values filled first, and the plugin receives each as that type, with a snapshot of the scenario's values, its files by path and, when recorded, its Git ref and workflow run. An error the plugin returns fails the step. The plugin changes the scenario only through its response, values then files, which Sauron applies before the step ends, so a later step reads what an earlier one set ({{ <ref id="REQ-F-007.3" /> }}).

**A sentence may use a custom type.** The configuration defines it under `types`, such as `{environment}`, and the plugin receives the base value: a string, an integer, a number or a boolean. A sentence that names a type the configuration does not define fails every command that launches the plugins. A value the type refuses fails the step, naming the placeholder.

**A plugin declares its settings.** Its schema gives each setting a type (string, number, bool, list of strings or object), says whether it is required and whether it is sensitive, and is the same whatever the settings. `run` and `validate` check the settings against it once every plugin has launched. Every failure is reported and the start fails before any feature file is read, naming the plugin and the path and never a value: `plugin "vault": settings: auth.tokn: unknown attribute` ({{ <ref id="REQ-F-007.4" /> }}).

**A setting can come from the environment.** `SAURON_PLUGIN_<NAME>_<PATH>`, the plugin's name and the setting's dotted path in upper case with every character outside `A-Z0-9` read as `_`, sets a string, a number or a bool, and wins over the configuration: `SAURON_PLUGIN_VAULT_AUTH_TOKEN` gives the plugin `vault` its setting `auth.token` ({{ <ref id="REQ-F-007.5" /> }}). A list is set only in the configuration. A sensitive setting comes only from its variable, and its value is masked in every output.

**A plugin can still refuse a setting.** `run` configures each plugin with its checked settings, in name order, before any scenario. A plugin that refuses one fails the run at once with its diagnostic, naming the plugin ({{ <ref id="REQ-F-007.6" /> }}), and the plugins after it are not configured. `validate` configures none and the vocabulary commands check no setting.

**Plugins start together.** They launch concurrently, at most one per logical CPU of the machine at once, counted for the whole process, and are listed in name order whatever order they finish in ({{ <ref id="NFR-PRF-001.1" /> }}). A plugin gets none of Sauron's environment: a value reaches it only as a setting.

**Both sides keep one contract.** Sauron and a plugin agree on a versioned protocol, and a host of another version is refused at the handshake. The SDK's CI fails when the generated gRPC code differs from the protobuf contracts it comes from ({{ <ref id="NFR-MNT-001.1" /> }}).

{% <devlab.details summary="Exact rules: keys, variables and diagnostics"> %}
The rules are on these pages:

- [Configuration](@/use/configuration.md#configuration): `plugins`, the schema, what each command does, the check, the types and the variables, and `types`.
- [The language](@/use/writing-scenarios.md#the-language): custom placeholders.
- [Hosting plugins](@/architecture/containers/sauron-cli/hosting-plugins.md): how Sauron launches, checks and configures them.
- [Settings schema](@/use/extend/plugin-contract.md#settings-schema), [Describing a sentence](@/use/extend/building-a-plugin.md#describing-a-sentence) and [Protocol](@/use/extend/plugin-contract.md#protocol): what a plugin author declares and what the two sides agree on.
{% </devlab.details> %}

{% <devlab.details summary="For engineers: where plugins live"> %}
The {{ <ref id="cmp.host.registry" /> }} launches the plugins, checks their settings and configures them; the {{ <ref id="cmp.host.launcher" /> }} starts each binary and the {{ <ref id="cmp.host.client" /> }} calls it. The {{ <ref id="cmp.int.catalog" /> }} reads the plugins' sentences with the rest. In the {{ <ref id="ctr.plugin" /> }}, {{ <ref id="cmp.sdk.extension" /> }} serves the operations, {{ <ref id="cmp.sdk.protocol" /> }} is what both sides agree on and {{ <ref id="cmp.sdk.api" /> }} holds the protobuf contract. The CLI's side is [Hosting plugins](@/architecture/containers/sauron-cli/hosting-plugins.md), the plugin's [Serving a plugin call](@/architecture/containers/sauron-plugin/serving-a-plugin-call.md), and the plugin itself [Sauron plugin](@/architecture/containers/sauron-plugin/_index.md). Plugins running out of process over gRPC are {{ <ref id="ADR-0004" /> }}, the settings schema and the rule that only a run configures a plugin are {{ <ref id="ADR-0005" /> }}, and custom types coming only from the configuration are {{ <ref id="ADR-0019" /> }}.
{% </devlab.details> %}

### Acceptance {#feat-05-acceptance}
