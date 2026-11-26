+++
title = "Design decisions"
description = "The decisions that shape how the Sauron CLI works inside, each with its context, the decision, the alternatives considered and its consequences."
weight = 5
aliases = ["decisions/adr-0006/", "decisions/adr-0008/", "decisions/adr-0009/", "decisions/adr-0010/", "decisions/adr-0012/", "decisions/adr-0013/", "decisions/adr-0014/", "decisions/adr-0016/", "decisions/adr-0017/", "decisions/adr-0023/", "decisions/adr-0024/", "decisions/adr-0025/"]

[extra]
kind = "adr"
audience = ["developer", "operator", "security", "plugin-author"]
level = "detail"

[[extra.records]]
id = "ADR-0006"
status = "accepted"
date = "2026-11-22"
dated_by = "commit"
supersedes = []
rules = ["cli/CONSTITUTION.md#providers", "cli/CONSTITUTION.md#layering-and-dependencies", "cli/README.md#contracts-internalintegrationservice"]
requirements = ["REQ-F-004"]
elements = ["cmp.int.contracts", "cmp.int.providers", "cmp.int.lifecycle"]

[[extra.records]]
id = "ADR-0008"
status = "accepted"
date = "2026-11-22"
dated_by = "commit"
supersedes = []
rules = ["cli/README.md#architecture", "cli/CONSTITUTION.md#layering-and-dependencies"]
elements = ["cmp.run.cmd", "cmp.run.usecase", "cmp.run.service", "cmp.run.execution", "cmp.run.app", "cmp.int.initializer"]

[[extra.records]]
id = "ADR-0009"
status = "accepted"
date = "2026-11-24"
dated_by = "commit"
supersedes = []
rules = ["cli/README.md#service-layer-internalservice"]
requirements = ["REQ-F-009"]
elements = ["cmp.run.execution", "cmp.run.discovery"]

[[extra.records]]
id = "ADR-0010"
status = "accepted"
date = "2026-11-25"
dated_by = "commit"
supersedes = []
rules = ["cli/README.md#service-layer-internalservice", "cli/CONSTITUTION.md#wiring"]
requirements = ["REQ-F-009"]
elements = ["cmp.run.execution"]

[[extra.records]]
id = "ADR-0012"
status = "accepted"
date = "2026-11-24"
dated_by = "commit"
supersedes = []
rules = ["cli/README.md#service-layer-internalservice"]
requirements = ["REQ-F-008"]
elements = ["cmp.run.service", "cmp.run.execution", "cmp.run.cmd", "ctr.report"]

[[extra.records]]
id = "ADR-0013"
status = "accepted"
date = "2026-11-24"
dated_by = "commit"
supersedes = []
rules = []
requirements = ["REQ-F-016"]
elements = ["cmp.run.telemetry", "cmp.run.execution", "ctr.report"]

[[extra.records]]
id = "ADR-0014"
status = "accepted"
date = "2026-11-24"
dated_by = "commit"
supersedes = []
rules = ["cli/CONSTITUTION.md#wiring"]
requirements = ["NFR-SEC-001", "NFR-SEC-002"]
elements = ["cmp.run.app", "cmp.run.config", "cmp.run.telemetry", "cmp.run.execution", "cmp.host.registry"]

[[extra.records]]
id = "ADR-0016"
status = "accepted"
date = "2026-11-24"
dated_by = "commit"
supersedes = []
rules = ["cli/README.md#entry-point-and-wiring"]
requirements = ["REQ-F-015"]
elements = ["cmp.run.main", "cmp.run.cmd", "cmp.run.execution", "cmp.int.initializer"]

[[extra.records]]
id = "ADR-0017"
status = "accepted"
date = "2026-11-23"
dated_by = "commit"
supersedes = []
rules = ["cli/README.md#integration-internalintegration", "cli/CONSTITUTION.md#providers"]
requirements = ["REQ-F-010"]
elements = ["cmp.int.initializer", "cmp.int.runtime", "cmp.int.toolkit", "cmp.run.execution", "cmp.host.registry"]

[[extra.records]]
id = "ADR-0023"
status = "accepted"
date = "2026-11-25"
dated_by = "commit"
supersedes = []
rules = ["cli/README.md#service-layer-internalservice"]
requirements = []
elements = ["cmp.int.initializer", "cmp.run.service", "cmp.run.execution", "ctr.report"]

[[extra.records]]
id = "ADR-0024"
status = "accepted"
date = "2026-11-26"
dated_by = "commit"
supersedes = []
rules = []
requirements = []
elements = ["cmp.run.telemetry", "ctr.report"]

[[extra.records]]
id = "ADR-0025"
status = "accepted"
date = "2026-11-24"
dated_by = "commit"
supersedes = []
rules = ["cli/CONSTITUTION.md#layering-and-dependencies"]
elements = ["cmp.int.toolkit", "cmp.run.config", "ctr.mavenregistry", "ctr.npmregistry", "ctr.containerregistry"]
+++

Each section below is one decision about how the Sauron CLI works inside: its status and date, its context, the decision, the alternatives considered and its consequences. The decisions that shape the system as a whole, its product contracts, the boundaries between its containers and its system-wide rules, are on [Decisions](@/decisions/system.md).

## Built-in capabilities {#adr-0006}

The Git hosts and engines are built into the CLI, not plugins, because they need the run's cleanup, engine facts and credentials; a Git host and an engine are separate contracts, so one repository can pair with another engine.

### Context

A scenario changes a repository on a Git host, GitLab or GitHub, and asserts on an engine. The engine is either the repository's own CI (GitLab CI, GitHub Actions), which reacts to the Git events the scenario causes, or Argo Workflows, which no Git event starts: Sauron submits a WorkflowTemplate with the branch or commit SHA in a parameter the configuration names.

The configuration holds exactly one repository and any number of named engines, each `$ref: repository` or `kind: argo-workflows`, and the scenarios of a command run on one of them ({{ <ref id="REQ-F-004" /> }}). A scenario never names its engine or its repository.

### Decision

GitLab, GitHub and Argo Workflows are compiled into the CLI and run in process. A Git host and an engine are separate contracts, and each scenario's driver pairs the two.

{% <deep title="For engineers"> %}
The providers are built in as `builtin/gitlab`, `builtin/github` and `builtin/argo`. The contracts stay apart: `integration/service` exposes `Repository`, the one Git host, and `Engine`, what runs workflows, with `GitEngine` embedding `Engine` for the repository's own CI. Only `integration/builtin` combines them, in `builtin.Driver`.
{% </deep> %}

The CLI CONSTITUTION states the rule under [Layering and dependencies](https://github.com/Delfimarime/sauron/blob/main/cli/CONSTITUTION.md#layering-and-dependencies) and the provider rules under [Providers](https://github.com/Delfimarime/sauron/blob/main/cli/CONSTITUTION.md#providers); the CLI README lists the contracts under [Contracts](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#contracts-internalintegrationservice).

### Alternatives considered

**Providers as plugins:** providers are core, and they need the run's lifecycle (cleanup, engine facts) and credentials, which the plugin protocol would then have to carry.

Repository and Engine are separate so that one repository can pair with a different engine (GitLab with Argo).

### Consequences

- Each scenario gets one driver ({{ <ref id="cmp.int.providers" /> }}): the Git provider's CI when the engine is `$ref: repository` or none is selected; otherwise the Git provider's `Repository` paired with Argo, whose cleanup undoes the engine's workflow runs, then the repository's.
- Argo Workflows is a plain `Engine`, not a `GitEngine`. The three Git-only sentences are bound all the same and fail with `integration.ErrNotGitEngine` when they run ({{ <ref id="REQ-F-004.3" /> }}); `sauron validate` reports them beforehand, and the vocabulary leaves them out.
- The driver factory has one switch on the repository kind and one on the engine kind. An unknown kind fails, naming it, and no kind falls back to another. Building a driver needs a repository, so `run` fails without one.
- A provider implements only the calls to its service; the rules every provider shares are in the building blocks `lifecycle` and `expect` ({{ <ref id="cmp.int.lifecycle" /> }}). What a provider cannot do returns its `ErrUnsupported`, as the README lists per provider.
- A provider value belongs to one scenario and pushes an undo the moment it creates something; workflow runs are cancelled or stopped, never deleted.
- Providers implement methods and never see the vocabulary: only the integration root binds the sentences.
- A plugin is not a provider. `plugin` never imports `service` or `builtin`, and a plugin adds sentences ({{ <ref id="ADR-0004" /> }}).
- The built-in tools and the providers never import each other; the tools reach an engine's artifacts only through `service.ArtifactSource`, which the driver embeds.

## A layered CLI with the integration behind a port {#adr-0008}

The CLI is layered as commands, use cases, a service layer and the integration, with one port between the last two, so engine and Git-host details stay out of the run logic and the service can be tested with fakes.

### Context

The CLI has three commands that load a configuration and do work, `run`, `validate` and `vocabulary`, and `version`, which loads none. Each of the three loads its configuration before anything starts and runs on an fx graph: the base graph that every invocation shares (the build, the configuration, its secret mask, telemetry, the HTTP client and the worker pool), plus the options of its use case.

A run discovers and parses feature files, plans suites and runs them on godog. Each scenario's steps need what knows the language: the sentences, the binder, the State, the providers, the tools and the plugins.

### Decision

The CLI is commands, use cases, a service layer and the integration, in that order. The service layer runs scenarios through one port that the integration implements.

{% <deep title="For engineers"> %}
The CLI is layered: `internal/cmd`, the cobra commands; `internal/usecase`, one use case per command behind the one contract `usecase.UseCase[R, O]`; `internal/service`, the service layer's contracts, implemented by `service/discovery` and `service/execution`; and `internal/integration`, the language and its binding. `internal/app` is the base graph, and only `internal/cmd` imports it. The service layer never imports the integration: the integration root implements the service layer's one port, `service.ScenarioInitializer`, with which the execution service binds every scenario's steps. depguard enforces the order.
{% </deep> %}

The CLI README describes the layers under [Architecture](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#architecture), and the CLI CONSTITUTION lists the import rules under [Layering and dependencies](https://github.com/Delfimarime/sauron/blob/main/cli/CONSTITUTION.md#layering-and-dependencies).

### Alternatives considered

**One flat package:** engine and Git-host details would leak into the run logic, and testing the service with fakes needs a port.

`validate` and `vocabulary` reading the integration's Catalog directly is accepted because they only read it.

### Consequences

- The {{ <ref id="cmp.run.execution" /> }} runs suites without knowing a sentence, a provider or a plugin: the injected {{ <ref id="cmp.int.initializer" /> }} binds each scenario. The engine facts come back through the `FactsReporter` the suite runner passes in, which returns nothing, so a report never fails a scenario.
- The integration root is the only part of `internal/integration` that imports `internal/service`, and only for the port and its two function types, `FeatureDir` and `FactsReporter`.
- The port is the service layer's, not the only way in: the validate and vocabulary use cases read the integration's `Catalog` directly, and `internal/usecase` is the only importer of the integration root outside it.
- A command adds the service scopes its use case needs beside the use case's options, `discovery` and `execution` for `run`, `discovery` for `validate`, so `internal/usecase` sees the service contracts only.
- Use cases never import cobra, pflag or `internal/cmd`. The application's core never imports cobra, `internal/cmd`, `internal/usecase`, `internal/service` or `internal/integration`. depguard enforces each rule.
- godog is confined: only the port and its mock, `service/execution`, the integration root, `integration/runtime` and `integration/plugin` import it.
- A command is tested through its sub-function with a mocked use case.

## Parallel execution with ordered groups {#adr-0009}

A run plans its scenarios into suites: one per group, run one scenario at a time, and one for the scenarios in no group, run in parallel, because one suite cannot keep a group in order while others run concurrently.

### Context

`sauron run` takes one feature file ({{ <ref id="ADR-0026" /> }}) or a book ({{ <ref id="FEAT-02" /> }}). Scenarios in no group run in parallel; the scenarios of a group run one at a time, in the order written, across the feature files of the run ({{ <ref id="REQ-F-009" /> }}). A scenario belongs to the group `<name>` when it is tagged `@sauron_group_<name>`, on its Feature, a Rule, the Scenario or Outline, or an Examples table.

### Decision

A run plans its scenarios into suites before any of them runs: one suite for the scenarios in no group, and one per group. A group's suite runs one scenario at a time, in the order written; the suite of the scenarios in no group runs them in parallel. Several suites run at once in one process.

{% <deep title="For engineers"> %}
godog (`cucumber/godog`) runs the scenarios of the feature files it is given, keeps those a tag filter selects, and runs them at one concurrency.

The {{ <ref id="cmp.run.execution" /> }} parses every feature file before anything runs, then plans the suites: one suite for the scenarios in no group, and one per group, each feature file holding only the suite's scenarios, with the tag filter that makes godog keep the same ones. Each suite runs on godog: a group's at concurrency 1, so its scenarios run in the order written; the suite of the scenarios in no group at max(N - G, 1), N being the run's permits and G the number of groups.
{% </deep> %}

The CLI README states the outcome under [Service layer](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#service-layer-internalservice), and Writing scenarios under [Units of test](@/use/writing-scenarios.md#units-of-test).

### Alternatives considered

**A Gherkin runner of Sauron's own:** it would re-implement parsing and step matching.

**A single godog run:** it cannot keep a group's scenarios in order while other scenarios run concurrently.

### Consequences

- A scenario in two different groups, or a group name with a `,`, a `~` or a `&&`, which godog would read as a tag expression, is a `group:` error found while parsing: `run` fails before any scenario runs ({{ <ref id="REQ-F-009.4" /> }}), and `validate` reports it for its file.
- The suite of the scenarios in no group exists only when one such scenario does; its tag filter excludes every group.
- A group spans feature files: its suite holds each feature file that has one of its scenarios, the files in path order.
- Every suite is a task of the run's pool, and the suite of the scenarios in no group runs them on godog's own goroutines. godog must share no state between suites, and a test run with the race detector guards it.
- The suite runner knows nothing of books. It returns only the suite's error and tells the run's monitor of every scenario it reached; a suite's error does not stop the suites behind it, and the run's error is that of the first admitted suite that failed.
- godog parses the files again, with other ids, so the plan, a suite, the report and the progress table find a scenario by its location, `path:line`.
- A scenario with no steps, which godog fails before any hook runs, is finished by the suite runner itself, and the count of finished scenarios is its check that godog ran every one.
- The suite runner makes a folder per feature file of a suite, with a random suffix, so every suite and every attempt has folders of its own.

## Bounded concurrency, groups admitted first {#adr-0010}

A run's permits admit whole suites, never a scenario, so a group's scenarios keep their order; the groups go first, sorted by name, so the run's order is deterministic.

### Context

A run has N permits: `execution.concurrency`, lowered to the selected engine's `concurrency` when that key is set ({{ <ref id="REQ-F-009.1" /> }}, {{ <ref id="REQ-F-009.2" /> }}). Its scenarios run as godog suites, one per group at concurrency 1 and one for the scenarios in no group at max(N - G, 1), G being the number of groups ({{ <ref id="ADR-0009" /> }}). A suite's concurrency is fixed for the run, and a suite keeps its worker for as long as its scenarios run.

### Decision

The permits admit whole suites, never a scenario. They are a `semaphore.Weighted` of N, made per run, and a suite holds as many permits as its concurrency. The run asks for each suite's permits in turn, all at once: the groups first, in the order of their names, then the suite of the scenarios in no group. It gives them back when the suite ends, whatever ends it. Each admitted suite runs as a task of a pool made for the run with one worker per suite, so a suite waits only for its permits, never for a worker.

Writing scenarios states the outcome under [Units of test](@/use/writing-scenarios.md#units-of-test), the CLI README under [Service layer](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#service-layer-internalservice), and the CLI CONSTITUTION the pool rule under [Wiring](https://github.com/Delfimarime/sauron/blob/main/cli/CONSTITUTION.md#wiring).

### Alternatives considered

**Admitting single scenarios:** a group's scenarios must run in order on one worker, and interleaving them with others would break that order.

Groups go first, sorted by name, so a run's order is deterministic.

### Consequences

- A group holds one permit for its whole life, and its permit is not lent to the scenarios in no group once the group has ended. The scenarios in no group hold their permits from when they get them until the last of them ends.
- A group's scenarios run one after another in the order written, across the run's feature files ({{ <ref id="REQ-F-009.3" /> }}).
- While a suite waits for its permits, its scenarios and those of the suites behind it show `Waiting`; the run sends `ScenarioWaiting` once for each.
- When the run is drained or cancelled before a suite has its permits, the scenarios of that suite and of the suites behind it are skipped, as drained or cancelled, without calling godog: no hook runs and no folder is made.
- A suite's wait is outside its scenarios' timeouts and durations.
- The suites run on a pool of their own, not on the application's, because a suite keeps its worker for as long as its scenarios run and must never wait for a worker or take one from the application's pool. The permits, not a pool, bound the scenarios' concurrency.
- A suite's error does not stop the suites behind it: their permits are still asked for, in the same order.

## Event-driven run reporting {#adr-0012}

A run tells what happens as events to monitors, such as the progress table, the report and the result, so a new output does not change the run's code and masking and serialized delivery are written once.

### Context

`sauron run` shows its progress as a table on the error output while it runs, chosen with `--progress` ({{ <ref id="REQ-F-008" /> }}) ({{ <ref id="FEAT-02" /> }}). It writes its report to the report directory as it goes, and prints the final table and sets its exit code from what ran. Its scenarios run on several suites at once, some of them on godog's own goroutines, and a step learns facts of the engine, such as a workflow run's URL, while it still waits. No output may hold a secret ({{ <ref id="ADR-0014" /> }}).

### Decision

The execution service tells what happens in a run as events to monitors. The progress table, the report directory and the run's result are each one of them.

{% <deep title="For engineers"> %}
The {{ <ref id="cmp.run.execution" /> }} tells what happens as events to a `Monitor`, a contract of the {{ <ref id="cmp.run.service" /> }}: `RunStarted`, `ScenarioWaiting`, `ScenarioStarted`, `StepStarted`, `StepFinished`, `ScenarioFactsChanged`, `ScenarioFinished`, `RunDraining` and `RunFinished`. Each run notifies one monitor, which passes every event to the result collector, to the plan's monitor, which `run` sets to its progress table, and to the report writer, through two decorators: one delivers one event at a time, the other masks the secrets.
{% </deep> %}

The CLI README states the outcome under [Service layer](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#service-layer-internalservice), and the Commands reference under [Commands and flags](@/use/commands.md#commands-and-flags).

### Alternatives considered

**The execution service calls the result collector, the progress table and the report writer directly:** every new output would change the run's code, and masking and serialized delivery would be repeated for each output.

### Consequences

- Events reach the monitors one at a time, in one global order, so a monitor needs no lock.
- The errors an event carries are masked with the command's secret mask as it holds them at that event, and still wrap the original error.
- The progress table is a monitor, and `--progress` picks how it is drawn: redrawn in place, appended, or not at all. Under `--progress auto` with `CI` set, it is appended ({{ <ref id="REQ-F-008.5" /> }}).
- The report writer is a monitor: it rewrites the files each event changes, so a run that stops leaves what it reached ({{ <ref id="ADR-0011" /> }}).
- The run's result is built from the `ScenarioFinished` events, and the final table from the result alone, not from the progress table.
- A step's engine facts reach the monitors as `ScenarioFactsChanged`, which only the report writer handles: a workflow run's URL is in the scenario's `overview.yaml` while the step that found it still waits on it.
- The plan's monitor is optional: a nil monitor is skipped.
- Every planned scenario ends with one `ScenarioFinished`, a skipped one included, and the suite runner counts them to check that godog ran every scenario.

## A per-scenario report with its own traces and logs {#adr-0013}

A run records one trace per scenario and files every span and log line by its trace id, so concurrent scenarios do not interleave and each scenario's folder holds its own spans and log lines next to its overview.

### Context

Only `sauron run` records traces, with OpenTelemetry; `validate` and `vocabulary` record none. Its log lines are ECS JSON on the error output, and it writes the report directory with one folder per scenario ({{ <ref id="ADR-0011" /> }}).

Scenarios in no group run in parallel, and several suites run at once in one process. A scenario's steps make HTTP requests and gRPC calls to plugins, and its cleanup runs after its last step. Before any scenario starts, the command has already parsed the feature files and started the plugins.

### Decision

`sauron run` records one trace per scenario, linked to the command's span. Under the scenario's span (`scenario <name>`) each step has a span (`step <text>`), never nested in the previous step's, and the HTTP requests and gRPC calls of a step and of the cleanup nest under them.

Every span and every log line is filed by its trace id. The `TraceFileRouter` maps a trace id to the `traces.jsonl` and `logs.jsonl` of a scenario's folder; a span or a line of no open trace goes to the files at the report's root.

Report and telemetry states the outcome under [Telemetry](@/use/report-and-telemetry.md#telemetry) and [Report directory](@/use/report-and-telemetry.md#report-directory).

### Alternatives considered

**One trace per run in one file at the report root:** concurrent scenarios would interleave in one large trace, and a scenario's folder should hold its own spans and log lines next to its overview.

### Consequences

- A scenario's folder holds the spans of its trace, its plugins' and its cleanup's among them, and the log lines that carry its `trace.id` ({{ <ref id="REQ-F-016.3" /> }}).
- The root's `traces.jsonl` holds the command's span, `discover`, `parse`, and whatever ended before the run started, the plugins' launch among it; its `logs.jsonl` holds the lines of no scenario's trace.
- A scenario's trace id is in its `overview.yaml`, and the `ScenarioStarted` event carries it.
- The scenario's span ends after its cleanup. A scenario that never started has no trace, and no telemetry files in its folder.
- Spans that end before the root's files open are held and written there first. Log lines written before then, such as a plugin's start-up, reach only the error output.
- Each span is written as one OTLP JSON line as it ends, not when the run ends.
- A telemetry file that cannot be written fails the run, as any report file does; the failure is not printed as a log line.

## Secrets masked at every output {#adr-0014}

Each command masks its secrets with one mask at every output, its log lines, spans and errors, because secrets also arrive in errors and plugin log lines Sauron does not write, and masking at the output covers every path.

### Context

A command holds the credentials of the configuration: the repository's token, the proxy's password, each engine's token, and each `http.servers` password, token and header value. In `run` and `validate` it also holds the value of each plugin setting the plugin's schema declares sensitive, which it learns only when the plugins start.

A command writes to several outputs: log lines on the error output and in the report's `logs.jsonl`, spans in `traces.jsonl` and on the console, the events that the report and the progress table read, the error it prints and, in `validate`, a line per feature file.

### Decision

Each command has one mask. `app.Execute` builds the command's `SecretMask` from the configuration's credentials. The log lines, the spans, the errors the events carry and, in `validate`, each file's path and error mask with it, writing `***` in a secret's place, and it masks the error `Execute` returns. The rest of an event is not masked: a step's text and a scenario's facts reach the report and the progress table as they are. Secrets are added to it while the command runs: the plugin registry adds each sensitive setting's value when the plugins start, before any plugin is configured and before any diagnostic is printed. No other code builds a mask; the CLI's CONSTITUTION gives the reason: a second instance would miss the secrets added to the first.

What may be secret is not written to the report at all: no parameter, and the configuration without its tokens, passwords or plugin settings. A sensitive setting comes only from its variable.

The rule is stated in the CLI CONSTITUTION's [Wiring](https://github.com/Delfimarime/sauron/blob/main/cli/CONSTITUTION.md#wiring), and the outcome in Report and telemetry, under [Telemetry](@/use/report-and-telemetry.md#telemetry) and [Report directory](@/use/report-and-telemetry.md#report-directory).

### Alternatives considered

**Redact at the source, never writing a value that carries a secret:** secrets reach the outputs through errors and plugin log lines that Sauron does not write itself, while masking at the output covers every path.

### Consequences

- An error or a log line that holds a credential reads `***` in the report and on the error output ({{ <ref id="NFR-SEC-001.1" /> }}), and so do the spans' names, status, attributes, events and links. A span's `url.full` loses its query.
- A secret added while the command runs is masked from then on; a text masked before it was added is not masked again.
- A sensitive plugin setting reads `***` ({{ <ref id="NFR-SEC-001.2" /> }}). A plugin's other settings are not masked.
- A short secret is kept, so it is masked wherever its text appears, the keys and fixed fields of a log line included.
- A number in a plugin's log lines or in a span attribute is masked when its shortest decimal form holds a secret; a number in another form, or one the plugin formats into text itself, is not.
- No report file holds a parameter's name or value ({{ <ref id="NFR-SEC-001.3" /> }}), nor the configuration's token or plugin settings ({{ <ref id="NFR-SEC-001.4" /> }}). Templates see only the configuration's public view.
- A sensitive setting in the file, in `--set` or in `SAURON_PLUGINS_*` is refused ({{ <ref id="NFR-SEC-002.3" /> }}), and its value is still added to the mask. A settings diagnostic names paths, types and variables, never a value.
- The mask applies once the configuration is loaded. A `repository.url` with credentials fails the load without quoting the URL, since the load fails before anything masks it.
- `vocabulary` reads no `SAURON_PLUGIN_*` variable and adds nothing to the mask.

## Graceful interruption: drain, cancel, kill {#adr-0016}

The first SIGINT drains a run, the second SIGINT or any SIGTERM cancels it, and the next SIGINT kills the process, so scenarios still clean up and a long drain can be hurried without a kill that skips cleanup.

### Context

A run changes real repositories and starts workflow runs, and each scenario undoes what it created when it ends: it deletes its new branches and cancels or stops the workflow runs that have not finished ({{ <ref id="REQ-F-010" /> }}). A run's scenarios may be running, waiting for their permits or not yet started when a signal arrives, and a command also starts and stops: it launches and configures the plugins before the run and closes them after ({{ <ref id="FEAT-02" /> }}).

### Decision

The first SIGINT drains a run, the second SIGINT or any SIGTERM cancels it, and the next SIGINT kills the process. Every scenario that ran still cleans up after a drain or a cancel.

{% <deep title="For engineers"> %}
The {{ <ref id="cmp.run.main" /> }} builds the root context and turns SIGINT and SIGTERM into it: the first SIGINT closes a drain channel, the second SIGINT or any SIGTERM cancels the context, and the default handling is then restored, so a further SIGINT kills the process. The root command hands the drain to every run.
{% </deep> %}

The Commands reference states the outcome under [Commands and flags](@/use/commands.md#commands-and-flags) (Signals), and the CLI README under [Entry point and wiring](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#entry-point-and-wiring). [Drain and cancel](@/architecture/containers/sauron-cli/drain-and-cancel.md) shows the states.

### Alternatives considered

**The first signal kills:** nothing is cleaned up, and branches, workflow runs and merge requests are left on the Git host and engine.

**Two steps (graceful, then kill):** there is no way to hurry a long drain except a kill that skips cleanup.

### Consequences

- A drain lets the running scenarios finish: no further scenario starts, those waiting or not yet started are skipped with the reason `drained`, and the running ones finish their steps and clean up ({{ <ref id="REQ-F-015.1" /> }}). The run's admission ends, while the steps and the cleanup keep the run's context.
- Only a run's scenarios drain. A first SIGINT in `validate` or `vocabulary`, or while `run` starts and configures its plugins or stops, cancels the command.
- A cancel interrupts the scenarios: those not started are skipped with the reason `cancelled`, or `drained` when a drain reached them first, and the step running in each scenario fails ({{ <ref id="REQ-F-015.2" /> }}, {{ <ref id="REQ-F-015.3" /> }}).
- The {{ <ref id="cmp.int.initializer" /> }} runs each scenario's cleanup on a context cut from the cancellation, so a cancelled scenario still undoes what it created.
- A program a cancelled step started gets SIGTERM, then SIGKILL after 5s.
- The application stops on a context the cancel does not end, so every plugin is closed after a cancel too.
- A drained run records `drained` and `drainedAt` in its `overview.yaml`, and the appended progress table writes its footer when the run starts draining.
- The report is rewritten as the run goes, so a run that is drained, cancelled or killed leaves what it reached.

## Scenario files on disk, one folder per scenario {#adr-0017}

Each scenario's files are real files in a folder of its own, shared by path and removed when the scenario ends, because programs and containers need real paths and the report must not fill with downloads.

### Context

A scenario's steps download files, packages and CI artifacts, and later steps check them: checksums, archive entries, text. A step runs a program or a container. A plugin is a separate process whose operations read files and make new ones. Scenarios in no group run in parallel and may overlap, so they may not share what another leaves behind. Every scenario cleans up when it ends, whatever its outcome ({{ <ref id="REQ-F-010" /> }}).

### Decision

A scenario's files are real files in a folder of its own, and steps and plugins share each one by its name, as its path. Each folder has one owner, which makes and removes it: each run makes its own temporary folder; the suite runner makes one in it per feature file of a suite; the {{ <ref id="cmp.int.initializer" /> }} makes each scenario's folder in its feature file's, and removes it, with every file in it, after the scenario's cleanup, whatever its outcome. The scenario's State ({{ <ref id="cmp.int.runtime" /> }}) names the files in the folder.

The [Glossary](@/concepts.md#glossary) defines the scenario file; the CLI README states the outcome under [Integration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#integration-internalintegration), and the CLI CONSTITUTION the owner rule under [Providers](https://github.com/Delfimarime/sauron/blob/main/cli/CONSTITUTION.md#providers).

### Alternatives considered

**An in-memory store:** programs, jars and containers need real paths.

**Inside the report directory:** the report would fill with downloads and large files, and it is the machine contract, not scratch space.

### Consequences

- When a scenario ends, its folder and its files are gone ({{ <ref id="REQ-F-010.4" /> }}); a scenario's files never outlive it.
- The folders are real folders, because plugins read and write them by path: files are read and written with `os`, and no filesystem is injected.
- A plugin receives the scenario's files by path, never their content, and the folder. It writes a file in the folder before naming it, and Sauron applies its file changes before the step ends ({{ <ref id="cmp.host.registry" /> }}).
- A file a step fetches is written under the scenario's folder, as a `.part` file until it is complete. A later step names it by its alias or its URL, and only a file given an alias (`as "<name>"`) is in the `.Files` dynamic values and reaches a plugin.
- Each program the {{ <ref id="cmp.int.toolkit" /> }} runs locally gets a new empty folder under the scenario's.
- An engine writes the job log it checks to a temporary file in the scenario's folder, and removes it once checked.
- Scenarios that overlap share no file: each folder has its own random name, and the suite runner gives every suite and every attempt folders of its own.
- A folder that cannot be made errors its scenario, and a scenario's folder that cannot be removed fails it; a feature file's or a run's folder that cannot be removed fails the suite or the run.
- The run's folder is not the report directory: the report holds each scenario's overview, steps, logs and traces, and no scenario file.

## Engine facts recorded as soon as known {#adr-0023}

Where a scenario ran in the engine is written to its overview as soon as a step learns it, so a run cancelled or killed in the middle of a step keeps the workflow run's id and URL, needed to find it and clean it up.

### Context

A scenario's steps change the repository and follow the engine: they push a branch, make a commit, open a merge request, and start or find workflow runs. A step that waits on a workflow run keeps checking until the scenario's context is done. The report's files are rewritten as the run goes, and a scenario's `overview.yaml` says where it ran ({{ <ref id="ADR-0011" /> }}).

### Decision

A scenario's engine facts are reported as soon as a step changes them. Through the `FactsReporter` of the initializer port, the integration tells the execution service everything known so far while or after a step changed it; the run sends a `ScenarioFactsChanged` event, and the report writer rewrites that scenario's `overview.yaml`. It writes them again when the step ends.

{% <deep title="For engineers"> %}
The integration binds a scenario's steps through the service layer's initializer port, which it implements; the execution service runs the scenarios and writes the report.
{% </deep> %}

Report and telemetry states the outcome under [Report directory](@/use/report-and-telemetry.md#report-directory), and the CLI README the contract under [Service layer](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#service-layer-internalservice).

### Alternatives considered

**Writing the facts only when the step ends:** a run cancelled or killed in the middle of a step would lose the workflow run's id and URL, which are needed to find it and clean it up.

### Consequences

- A workflow run's URL is in the scenario's `overview.yaml` while the step that found it still waits on it.
- Each fact is left out until a step learns it: `branch`, `commit`, `mergeRequest` (`id`, `url`), `gitEvent` (`push` or `merge_request`) and `gitEventAt`, and `workflows`, every workflow run the scenario started or found, in order, each with its `id` and `url`.
- The `FactsReporter` returns nothing, so a report never fails a scenario.
- The event rewrites only the scenario's `overview.yaml`: not its `bdd.txt`, nor the run's `overview.yaml`.
- No other monitor reads the event, so the progress table shows none of these facts.

## Telemetry stays local: no network export {#adr-0024}

A run writes its spans only to the report's files, and to the error output on request, because the report already holds every span and network export would add configuration, credentials and a collector to reach.

### Context

`sauron run` records OpenTelemetry spans: the command's, one trace per scenario with a span per step, and a span for each HTTP request and gRPC call ({{ <ref id="ADR-0013" /> }}). The spans are masked before they are written ({{ <ref id="ADR-0014" /> }}). OpenTelemetry defines environment variables that choose an exporter (`OTEL_TRACES_EXPORTER`), where it sends spans and how, and how spans are sampled.

### Decision

Sauron exports no span over the network. `run` writes every span to the report's `traces.jsonl` files, and also to the error output when `OTEL_TRACES_EXPORTER` is `console`. No network exporter exists in the CLI.

Report and telemetry states the outcome under [Telemetry](@/use/report-and-telemetry.md#telemetry).

### Alternatives considered

**The OTLP exporters, which existed until 2026-11-26:** the report directory already holds every span, and network export adds configuration, credentials, a collector to reach and dependencies to a CLI that runs inside CI.

### Consequences

- Sauron reads none of OpenTelemetry's exporter endpoint, header or protocol variables.
- Any other value of `OTEL_TRACES_EXPORTER` (`otlp`, `none`, an unknown name) is ignored, with no error and no warning: the spans go to the files only.
- Every span is recorded: `OTEL_TRACES_SAMPLER` and `OTEL_TRACES_SAMPLER_ARG` are ignored.
- `validate` and `vocabulary` record no span and read no `OTEL_*` variable.
- Plugins get none of Sauron's environment, `OTEL_*` included; their spans come back to Sauron and go where Sauron's go ({{ <ref id="ADR-0015" /> }}).
- With `console`, each span is one OTLP JSON line on the error output, masked as in the files and written as log lines are, so above the live table.
- The `traces.jsonl` files are OTLP JSON Lines, one span per line with its resource and scope, ids in hex, as a collector reads them. Sauron sends them nowhere.

## The host's registry configuration reused; no package clients run {#adr-0025}

Registries and credentials come from the configuration's servers or the host's tool files, and no package client runs: a client must be on the host, is slow and its configuration has side effects, and the host already holds the credentials.

### Context

The package and image sentences read registries: they check that a Maven or npm package exists, download one, and read an image's manifest and config. Each registry may need a credential.

The operator's host often holds what those registries need already, in the files its own tools keep: Maven's `settings.xml`, npm's `.npmrc`, pnpm's `rc`, Yarn's `.yarnrc.yml` and `.yarnrc`, a netrc file, Docker's `config.json` with its credential helpers, and Podman's `auth.json`.

### Decision

Sauron takes a registry and its credentials from the configuration's `http.servers` or from the host's own tool files, reads those files itself and never runs a package client.

- `registries.maven.server` and `registries.npm.server` name an `http.servers` entry, whose URL is the registry and whose credentials apply. A server's credentials may come from the host too: the security type `netrc` reads the login and password of the server's host, and `maven` a `<server>` of `settings.xml`.
- With no server, Maven is Maven Central, or the mirror of Central that the host's `settings.xml` sets, and npm reads the host's npm, pnpm or Yarn configuration, as `registries.npm.client` chooses. Sauron never runs the client.
- Image credentials are the host's: Docker's `config.json` and credential helpers, Podman's `auth.json`. `http.servers` does not apply to images.

The Configuration reference states the outcome under [Configuration](@/use/configuration.md#configuration) (`registries` and `http`): authentication is what the host already has, and Sauron stores no new secret. The CLI CONSTITUTION's [Layering and dependencies](https://github.com/Delfimarime/sauron/blob/main/cli/CONSTITUTION.md#layering-and-dependencies) holds the rule for the host's paths.

### Alternatives considered

**Running `mvn` or `npm` to fetch:** those tools would have to be on the host, it is slow, and their configuration has side effects.

**Credentials only in Sauron's configuration:** it would duplicate what the host's tools already hold.

### Consequences

- `registries` holds no secret, so it is part of the configuration's public view, the only view a scenario's dynamic values read.
- The host's paths are resolved once, when the configuration loads, each from its variable when set (`NETRC`, `MAVEN_SETTINGS`, `NPM_CONFIG_USERCONFIG`, `XDG_CONFIG_HOME`), else under the home directory. A tool never looks a path up in the environment.
- A `netrc` or `maven` server is read once when the run starts: a missing file, machine or server fails the start, and so does an unset variable or an encrypted password in a `maven` server's entry. A malformed file, an encrypted password or an unset variable in the entry of a mirror fails each Maven step instead, so a run with no Maven step is unaffected.
- An encrypted Maven password (`{…}`) is refused with an error saying so, and Maven profiles are not read. In the npm files, `${ENV}` is expanded when the value is used, and an unset variable is an error.
- No npm, pnpm, Yarn or Maven process runs: only the process runner, which runs a scenario's programs and the container runtime's CLI, and the plugin launcher start a process.
- A debug log names the file that gave an npm registry, never the secret.
- The credentials read from the host's files are not part of the configuration, so the secret mask does not hold them; {{ <ref id="THR-001" /> }} lists them among what remains.
