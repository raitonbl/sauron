+++
title = "Sauron CLI"
description = "The decisions that shape how the Sauron CLI works inside, each with its context, the decision, the alternatives considered and its consequences."
weight = 10

[extra]
kind = "adr"
audience = ["developer", "operator", "security", "plugin-author"]

[[extra.records]]
id = "ADR-0017"
status = "accepted"
date = "2026-11-22"
elements = ["cmp.run.cmd", "cmp.run.usecase", "cmp.run.service", "cmp.run.execution", "cmp.run.app", "cmp.int.initializer"]

[[extra.records]]
id = "ADR-0018"
status = "accepted"
date = "2026-11-22"
requirements = ["REQ-F-004"]
elements = ["cmp.int.contracts", "cmp.int.providers", "cmp.int.lifecycle"]

[[extra.records]]
id = "ADR-0019"
status = "accepted"
date = "2026-11-24"
elements = ["cmp.int.toolkit", "cmp.run.config", "ctx.artifactory"]

[[extra.records]]
id = "ADR-0020"
status = "accepted"
date = "2026-11-23"
requirements = ["REQ-F-010"]
elements = ["cmp.int.initializer", "cmp.int.runtime", "cmp.int.toolkit", "cmp.run.execution", "cmp.host.registry"]

[[extra.records]]
id = "ADR-0021"
status = "accepted"
date = "2026-11-24"
requirements = ["REQ-F-009"]
elements = ["cmp.run.execution", "cmp.run.discovery"]

[[extra.records]]
id = "ADR-0022"
status = "accepted"
date = "2026-11-29"
requirements = ["REQ-F-009"]
elements = ["cmp.run.execution", "cmp.run.app", "cmp.host.registry"]

[[extra.records]]
id = "ADR-0023"
status = "accepted"
date = "2026-12-21"
requirements = ["REQ-F-015"]
elements = ["cmp.run.main", "cmp.run.cmd", "cmp.run.execution", "cmp.int.initializer"]

[[extra.records]]
id = "ADR-0024"
status = "accepted"
date = "2026-11-24"
requirements = ["NFR-SEC-001", "NFR-SEC-002"]
elements = ["cmp.run.cmd", "cmp.run.app", "cmp.run.config", "cmp.run.telemetry", "cmp.run.execution", "cmp.host.registry"]

[[extra.records]]
id = "ADR-0025"
status = "accepted"
date = "2026-11-24"
requirements = ["REQ-F-008"]
elements = ["cmp.run.service", "cmp.run.execution", "cmp.run.cmd", "ctr.report"]

[[extra.records]]
id = "ADR-0026"
status = "accepted"
date = "2026-11-24"
requirements = ["REQ-F-016"]
elements = ["cmp.run.telemetry", "cmp.run.execution", "ctr.report"]

[[extra.records]]
id = "ADR-0027"
status = "accepted"
date = "2026-11-25"
requirements = []
elements = ["cmp.int.initializer", "cmp.run.service", "cmp.run.execution", "ctr.report"]

[[extra.records]]
id = "ADR-0028"
status = "accepted"
date = "2026-11-26"
requirements = []
elements = ["cmp.run.telemetry", "ctr.report"]

[[extra.records]]
id = "ADR-0037"
status = "accepted"
date = "2026-12-21"
requirements = ["REQ-F-015"]
elements = ["cmp.run.execution", "ctr.report"]
+++

Each section below is one decision about how the Sauron CLI works inside: its status and date, its context, the decision, the alternatives considered and its consequences. The decisions that shape the system as a whole, its product contracts, the boundaries between its containers and its system-wide rules, are on [Decisions](@/specification/decisions/_index.md).

## The CLI is modules that meet through services, each layered; the commands compose {#adr-0017}

The CLI is modules that meet only through each other's services, each layered inside, and only the commands compose them, so a module changes without touching another and engine and Git-host details stay out of the run logic.

### Context

Every command of the CLI, the web server included, loads its configuration before anything starts and runs on a base graph every invocation shares, plus what its use cases need.

A run discovers and parses feature files, plans suites and runs them on the scenario runner, and each scenario's steps need what knows the language: the sentences, the providers, the tools and the plugins.

Projects are a domain of their own ({{ <ref id="ADR-0011" /> }}) that works with executions both ways: an execution reads a project's files, and a project cannot be removed while one of its executions runs. The web app's pages join projects with their executions, over one API contract ({{ <ref id="ADR-0015" /> }}).

### Decision

The CLI is four modules, each with its own use cases and services: app, the base graph every command shares; project, the local and Git projects; execution, the executions with the vocabulary and the plugins they run with; and console, the HTTP API and the embedded web app, which joins the other modules for its pages. The commands and the console's HTTP API are the adapters that call the use cases.

- **Each module is layered,** each layer calling only the one below it or a contract of it: the adapters, the use cases, then the services. In execution, the integration below the services holds the language: the sentences, their binding, the built-in clients and tools, and the plugins. The service layer runs scenarios only through the {{ <ref id="cmp.int.initializer" /> }}, which the integration implements, and never learns a sentence, a provider or a plugin.
- **A module calls another only through that module's services,** never its use cases. Only the console serves a route or knows an HTTP status.
- **Project depends on execution, never the reverse.** Execution declares what it needs from a project, its metadata and a read-only tree of its files, and keeps the parsing and validating of feature files.
- **Removing a project and starting one of its executions are serialised** under the per-project lock execution holds from resolving a project to registering an execution. What project provides never calls back into execution, so the lock cannot deadlock.
- **Only the commands compose.** One builder makes every command's graph and each execution's, and each module's one entry point provides only its own products. A graph's variants are options of that entry point, and the graph builds only what a command uses.

No layer or module depends on one above it, and lint rules enforce each import rule.

### Alternatives considered

**One flat package:** engine and Git-host details would leak into the run logic, and testing the service with fakes needs a contract to fake.

**One use-case layer and one service layer across the whole CLI:** running executions, reading projects and serving the web API would share them, and projects fit no slice of the run logic.

**Modules that compose the modules they depend on:** composition would have two owners, and the graph a command ships would not be the one its tests build.

**Calling another module's use cases:** the request validation would run twice, and modules would be coupled to the HTTP API's errors.

**An HTTP adapter per module:** two route sets and two sources for one API contract.

**Execution depending on project:** removing a project must know about running executions, so the reverse dependency would make an import cycle.

**Checking for running executions in the console before removing:** an execution can start between the check and the removal.

### Consequences

- The engine facts come back to the {{ <ref id="cmp.run.execution" /> }} through a reporter that returns nothing, so a report never fails a scenario.
- Outside the integration, only the validate and vocabulary use cases, which only read its catalog of sentences, and the commands, which compose it, depend on it.
- A removal never deletes the files of a running execution, and execution cannot change a project's files.
- A command is tested with a fake use case, and the commands' tests build the application's own base graph; a test proves a `validate` graph builds none of the run's dependencies.

## Built-in capabilities {#adr-0018}

The Git hosts and engines are built into the CLI, not plugins, because they need the run's cleanup, engine facts and credentials; a Git host and an engine are separate contracts, so one repository can pair with another engine.

### Context

A scenario changes a repository on a Git host, GitLab or GitHub, and asserts on an engine. The engine is either the repository's own CI (GitLab CI, GitHub Actions), which reacts to the Git events the scenario causes, or Argo Workflows, which no Git event starts: Sauron submits a WorkflowTemplate with the branch or commit SHA in a parameter the configuration names.

The configuration holds exactly one repository and any number of named engines, each `$ref: repository` or `kind: argo-workflows`, and the scenarios of a command run on one of them ({{ <ref id="REQ-F-004" /> }}). A scenario never names its engine or its repository.

### Decision

GitLab, GitHub and Argo Workflows are compiled into the CLI and run in process. A Git host and an engine are separate contracts: the Git host is the one repository a scenario changes, and the engine runs its workflows. An engine that is the repository's own CI also reacts to the Git events the scenario causes, and may start a workflow on a merge request. Each scenario's driver pairs the configured repository with the selected engine, and nothing else combines them.

The built-in tools (HTTP downloads, checksums, archives, packages, images, programs and containers) and the providers never reach each other directly: a tool reads an engine's artifacts only through what the driver hands it. Scenarios share no state.

### Alternatives considered

**Providers as plugins:** providers are core, and they need the run's lifecycle (cleanup, engine facts) and credentials, which the plugin protocol would then have to carry.

Repository and Engine are separate so that one repository can pair with a different engine (GitLab with Argo).

### Consequences

- Each scenario gets one driver ({{ <ref id="cmp.int.providers" /> }}): the Git host's own CI when the engine is `$ref: repository` or none is selected; otherwise the Git host paired with Argo, whose cleanup undoes the engine's workflow runs, then the repository's.
- Argo Workflows reacts to no Git event. The three Git-only sentences are bound all the same and fail when they run, saying the engine is not the repository's CI ({{ <ref id="REQ-F-004.3" /> }}); `sauron validate` reports them beforehand, and the vocabulary leaves them out. GitHub's CI reacts to Git events but cannot start a workflow on a merge request: there that sentence fails, and is reported and left out the same way.
- One choice on the repository kind and one on the engine kind build the driver. An unknown kind fails, naming it, and no kind falls back to another. Building a driver needs a repository, so `run` fails without one.
- A provider implements only the calls to its service; the rules every provider shares are in common building blocks ({{ <ref id="cmp.int.lifecycle" /> }}). What a provider cannot do fails as unsupported, matching the list under "What each built-in integration does not support" in [The language](@/reference/language.md#the-language), but the start on a pull request: GitHub's CI has no method for it, and the sentence is refused before a provider is called.
- A provider value belongs to one scenario and pushes an undo the moment it creates something; workflow runs are cancelled or stopped, never deleted.
- Providers implement calls and never see the vocabulary: the sentences are bound to those calls in one place.
- A plugin is not a provider: it adds sentences and never implements the Git host or the engine ({{ <ref id="ADR-0005" /> }}).
- The built-in tools and the providers never depend on each other; a tool reaches an engine's artifacts only through the driver.

## The host's registry configuration reused; no package clients run {#adr-0019}

Registries and credentials come from the configuration's servers or the host's tool files, and no package client runs: a client must be on the host, is slow and its configuration has side effects, and the host already holds the credentials.

### Context

The package and image sentences read registries: they check that a Maven or npm package exists, download one, and read an image's manifest and config. Each registry may need a credential.

The operator's host often holds what those registries need already, in the files its own tools keep: Maven's `settings.xml`, npm's `.npmrc`, pnpm's `rc`, Yarn's `.yarnrc.yml` and `.yarnrc`, a netrc file, Docker's `config.json` with its credential helpers, and Podman's `auth.json`.

### Decision

Sauron takes a registry and its credentials from the configuration's `http.servers` or from the host's own tool files, reads those files itself and never runs a package client.

- `registries.maven.server` and `registries.npm.server` name an `http.servers` entry, whose URL is the registry and whose credentials apply. A server's credentials may come from the host too: the security type `netrc` reads the login and password of the server's host, and `maven` a `<server>` of `settings.xml`.
- With no server, Maven is Maven Central, or the mirror of Central that the host's `settings.xml` sets, and npm reads the host's npm, pnpm or Yarn configuration, as `registries.npm.client` chooses. Sauron never runs the client.
- Image credentials are the host's: Docker's `config.json` and credential helpers, Podman's `auth.json`. `http.servers` does not apply to images.

The Configuration reference states the outcome under [Configuration](@/reference/configuration.md#configuration) (`registries` and `http`): authentication is what the host already has, and Sauron stores no new secret. Of the host's paths, each tool receives only its own, and what a missing file means is the tool's to say.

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

## Scenario files on disk, one folder per scenario {#adr-0020}

Each scenario's files are real files in a folder of its own, shared by path and removed when the scenario ends, because programs and containers need real paths and the report must not fill with downloads.

### Context

A scenario's steps download files, packages and CI artifacts, and later steps check them: checksums, archive entries, text. A step runs a program or a container. A plugin is a separate process whose operations read files and make new ones. Scenarios in no group run in parallel and may overlap, so they may not share what another leaves behind. Every scenario cleans up when it ends, whatever its outcome ({{ <ref id="REQ-F-010" /> }}).

### Decision

A scenario's files are real files in a folder of its own, and steps and plugins share each one by its name, as its path. Each folder has one owner, which makes and removes it: each run makes its own temporary folder; the suite runner makes one in it per feature file of a suite; the {{ <ref id="cmp.int.initializer" /> }} makes each scenario's folder in its feature file's, and removes it, with every file in it, after the scenario's cleanup, whatever its outcome. The scenario's State ({{ <ref id="cmp.int.runtime" /> }}) names the files in the folder.

The [Glossary](@/reference/glossary.md) defines the scenario file.

### Alternatives considered

**An in-memory store:** programs, jars and containers need real paths.

**Inside the report directory:** the report would fill with downloads and large files, and it is the machine contract, not scratch space.

### Consequences

- When a scenario ends, its folder and its files are gone ({{ <ref id="REQ-F-010.4" /> }}); a scenario's files never outlive it.
- The folders are real folders, because plugins read and write them by path: files are read and written on disk, and no filesystem is injected.
- A plugin receives the scenario's files by path, never their content, and the folder. It writes a file in the folder before naming it, and Sauron applies its file changes before the step ends ({{ <ref id="cmp.host.registry" /> }}).
- A file a step fetches is written under the scenario's folder, as a `.part` file until it is complete. A later step names it by its alias or its URL, and only a file given an alias (`as "<name>"`) is in the `.Files` dynamic values and reaches a plugin.
- Each program the {{ <ref id="cmp.int.toolkit" /> }} runs locally gets a new empty folder under the scenario's.
- An engine writes the job log it checks to a temporary file in the scenario's folder, and removes it once checked.
- Scenarios that overlap share no file: each folder has its own random name, and the suite runner gives every suite and every attempt folders of its own.
- A folder that cannot be made errors its scenario, and a scenario's folder that cannot be removed fails it; a feature file's or a run's folder that cannot be removed fails the suite or the run.
- The run's folder is not the report directory: the report holds each scenario's overview, steps, logs and traces, and no scenario file.

## Parallel execution with ordered groups {#adr-0021}

A run plans its scenarios into suites: one per group, run one scenario at a time, and one for the scenarios in no group, run in parallel, because one suite cannot keep a group in order while others run concurrently.

### Context

`sauron run` takes one feature file ({{ <ref id="ADR-0001" /> }}) or a project ({{ <ref id="FEAT-02" /> }}). Scenarios in no group run in parallel; the scenarios of a group run one at a time, in the order written, across the feature files of the run ({{ <ref id="REQ-F-009" /> }}). A scenario belongs to the group `<name>` when it is tagged `@sauron_group_<name>`, on its Feature, a Rule, the Scenario or Outline, or an Examples table.

### Decision

A run plans its scenarios into suites before any of them runs: one suite for the scenarios in no group, and one per group. A group's suite runs one scenario at a time, in the order written; the suite of the scenarios in no group runs them in parallel. Several suites run at once in one process.

{% <devlab.details summary="For engineers"> %}
The {{ <ref id="cmp.run.execution" /> }} parses every feature file before anything runs, then plans the suites: one suite for the scenarios in no group, and one per group, each feature file holding only the suite's scenarios. Each suite runs on the scenario runner: a group's at concurrency 1, so its scenarios run in the order written; the suite of the scenarios in no group at the run's concurrency N.
{% </devlab.details> %}

[Units of test](@/concepts/units-of-test.md) states the outcome.

### Alternatives considered

**A Gherkin runner of Sauron's own:** it would re-implement parsing and step matching.

**A single suite:** it cannot keep a group's scenarios in order while other scenarios run concurrently.

### Consequences

- A scenario in two different groups, or a group name with a `,`, a `~` or a `&&`, is a `group:` error found while parsing: `run` fails before any scenario runs ({{ <ref id="REQ-F-009.3" /> }}), and `validate` reports it for its file.
- The suite of the scenarios in no group exists only when one such scenario does.
- A group spans feature files: its suite holds each feature file that has one of its scenarios, the files in path order.
- A group's scenarios run one after another in the order written, across the run's feature files ({{ <ref id="REQ-F-009.2" /> }}).
- The suite of the scenarios in no group runs them on the scenario runner's own goroutines. The scenario runner must share no state between suites, and a test run with the race detector guards it.
- The suite runner knows nothing of projects. It returns only the suite's error and publishes an event for every scenario it reached; a suite's error does not stop the other suites, and the run's error is that of the first suite that failed, the groups by name, then the scenarios in no group.
- The plan, a suite, the report and the run's lines on the error output find a scenario by its location, `path:line`.
- A scenario with no steps is finished by the suite runner itself, and the count of finished scenarios is its check that the scenario runner ran every one.
- The suite runner makes a folder per feature file of a suite, with a random suffix, so every suite and every attempt has folders of its own.

## Scenarios bounded per process and per run; executions unbounded {#adr-0022}

A process runs no more scenarios at once than the machine has CPUs, however many executions it holds, and a run takes N slots from that bound; executions themselves are unbounded and share no plugin process.

### Context

A run runs at most N scenarios at once: `run --concurrency`, or the maximum concurrency of the execution made in the web app, 1 by default and at most the machine's logical CPUs ({{ <ref id="REQ-F-009.1" /> }}). Its scenarios run as suites, one per group at concurrency 1 and one for the scenarios in no group at N ({{ <ref id="ADR-0021" /> }}). A suite keeps its task for as long as its scenarios run.

The web app holds several executions in one process, and each starts the plugins it needs. A plugin is configured once per process, with one execution's settings and secrets. The expected sizes are hundreds of scenarios per run, two to five executions and a handful of plugins.

### Decision

The process has one pool with no limit, and every other pool is a part of it: one limits the scenarios running at once in the whole process to the machine's logical CPUs, one limits plugin starts to the same number, and one runs the suites, with no limit. A run takes N slots from the scenario limit, and all its suites draw on those N slots, so a run never runs more than N scenarios at once. Every suite starts at once and keeps its task while its scenarios run, so a suite never waits for a worker; only a scenario waits, for a slot.

What only waits (an execution's run, the readers of its events, an open event stream, a run's cancel watcher) runs on the pool with no limit directly, so no task waits for a task of the same limited pool or of a limited pool above it. The application's stop waits for every task, for at most 15 seconds.

**Executions are unbounded.** Every limit belongs to the process, so executions share it: the web server starts every execution at once, and only their scenarios, and their plugin starts, wait for each other. There is no queued state and no configuration key for one; a bound on executions is added only when a measurement shows a cost.

**A plugin process belongs to one execution's graph** and is never shared between executions.

[Units of test](@/concepts/units-of-test.md) states the outcome.

{% <devlab.details summary="For engineers"> %}
The base graph builds the tree: the process's pool, the scenarios' and the plugins' parts at the machine's logical CPUs each, and the suites' part with no limit. Its stop hook is the pool's own and is the last to stop, after everything that submits to its parts. The pool does not recover a panic, since a recovered panic in a task someone waits for would hang whoever waits; a suite's task and a plugin's start recover theirs into the task's error, so a panic still fails the run with an error. The runner takes the run's N slots from the scenarios' part, and refuses an N above it with `config: invalid: concurrency N: at most M`.
{% </devlab.details> %}

### Alternatives considered

**A bound on executions before a measurement:** whether executions cost anything at the expected sizes is not measured, and a change justified by performance carries its measurement.

**Plugin processes shared between executions:** a plugin is configured once per process, with one execution's settings and secrets, so sharing its process would break the isolation between executions with different parameters.

### Consequences

- A scenario takes one of the run's slots before it binds its steps, and gives it back after its cleanup. A scenario that has not taken one shows `PENDING`, and its wait is outside its timeout and its duration.
- When the run is cancelled, a scenario that has not taken a slot ends `CANCELLED` with an error naming the cancel (a drain, which no signal now asks for, did the same), without calling the scenario runner: no hook runs and no folder is made.
- `run --concurrency` above the machine's logical CPUs is refused before anything starts.
- Plugins start at most one per logical CPU in the whole process, so one execution may wait for another's plugins to start.

## Graceful interruption: cancel, then kill {#adr-0023}

The first SIGINT or SIGTERM cancels a run and the next signal ends the process, so Ctrl+C stops an execution the way the web app's Stop does, every scenario still cleans up, and a stuck cleanup can be cut short.

### Context

A run changes real repositories and starts workflow runs, and each scenario undoes what it created when it ends: it deletes its new branches and cancels or stops the workflow runs that have not finished ({{ <ref id="REQ-F-010" /> }}). A run's scenarios may be running, waiting for a slot or not yet started when a signal arrives, and a command also starts and stops: it launches and configures the plugins before the run and closes them after ({{ <ref id="FEAT-02" /> }}). The web server holds several executions, each in a graph of its own with its own plugins, and a step may start programs.

The first SIGINT used to drain a run, letting the running scenarios finish, and only a second one cancelled it. The web app has one way to end an execution, Stop, which cancels it, and the terminal now follows and stops the web app's executions too, so the two ways of stopping one execution would differ.

### Decision

The first SIGINT or SIGTERM cancels a run, and the next signal ends the process. No signal drains. Every scenario that ran still cleans up after a cancel. Outside a run, and while the command stops, the first signal cancels the command and the second ends the process.

A command that follows an execution the server runs asks the server to cancel it on the first signal, as the web app's Stop does, and keeps following it until it ends; the next signal stops following and leaves the server to finish the cancel.

When a signal ends Sauron, or Sauron exits while a step is still stopping, every step's program still running, with every program it started, is killed before the process ends; a plugin process is not.

Every graph's stop is bounded by 15 seconds. At its graph's stop the scheduler stops every execution, then waits for the runs a cut-short stop cancelled; in the server's graph the plugin processes and the pools are closed before that wait, so a run that outlasts the deadline cannot keep them alive.

{% <devlab.details summary="For engineers"> %}
The {{ <ref id="cmp.run.main" /> }} builds the root context and turns SIGINT and SIGTERM into it: the first signal cancels the context and the next ends the process. The command publishes one state, what it is doing now, and the signal handler alone reads it to decide what a signal does. While the web app serves, the first signal refuses new executions and cancels the unfinished ones; the second ends the wait and the third the process, as [Signals](@/reference/commands.md#signals) says. A step's program starts in its own process group, which the forced exit kills.
{% </devlab.details> %}

The Commands reference states the outcome under [Signals](@/reference/commands.md#signals). [Cancel and kill](@/concepts/architecture/sauron-cli/drain-and-cancel.md) shows the states.

### Alternatives considered

**The first signal kills:** nothing is cleaned up, and branches, workflow runs and merge requests are left on the Git host and engine.

**The first SIGINT drains, the second cancels:** the terminal would stop an execution one way and the web app another, and an execution followed from the terminal would need a drain the web API does not offer.

**Each command deciding what a signal does:** whether the first signal cancels would be decided in two places, with two flags, two goroutines and two contexts.

**Every caller stopping the scheduler:** every path of every command would have to stop it.

### Consequences

- A cancel interrupts the scenarios: those not started end `CANCELLED`, and the step running in each scenario fails ({{ <ref id="REQ-F-015.2" /> }}, {{ <ref id="REQ-F-015.3" /> }}). The run ends cancelled, whatever the scenarios that finished before it.
- A long run can no longer be told to let its running scenarios finish: the first signal fails the step each one is running.
- The {{ <ref id="cmp.int.initializer" /> }} runs each scenario's cleanup on a context cut from the cancellation, so a cancelled scenario still undoes what it created.
- A program a cancelled step started gets SIGTERM, then SIGKILL after 5s, and a forced exit leaves no step's program behind.
- The application stops on a context the cancel does not end, so every plugin is closed after a cancel too.
- A report or a history written before this record may still hold the reason `drained`; nothing written now does.
- The criterion of {{ <ref id="REQ-F-015" /> }} that a drain lets the running scenarios finish ({{ <ref id="REQ-F-015.1" /> }}) no longer holds and is rewritten.

## Secrets masked at every output {#adr-0024}

Each command masks its secrets with one mask at every output, its log lines, spans and errors, because secrets also arrive in errors and plugin log lines Sauron does not write, and masking at the output covers every path.

### Context

A command holds the credentials of the configuration: the repository's token, the proxy's password, each engine's token, and each `http.servers` password, token and header value. In `run` and `validate` it also holds the value of each plugin setting the plugin's schema declares sensitive, which it learns only when the plugins start.

A command writes to several outputs: log lines on the error output and in the report's `logs.jsonl`, spans in `traces.jsonl` and on the console, the events that the report and the lines on the error output read, the error it prints and, in `validate`, a line per feature file.

### Decision

Each command has one mask. The application's base graph builds the command's mask from the configuration's credentials. The log lines, the spans, the errors the events carry and, in `validate`, each file's path and error mask with it, writing `***` in a secret's place, and it masks the error the command returns. The rest of an event is not masked: a step's text and a scenario's facts reach the report as they are; each line on the error output is masked as a whole. Secrets are added to it while the command runs: the plugin registry adds each sensitive setting's value when the plugins start, before any plugin is configured and before any diagnostic is printed. No other code outside the tests builds a mask: a second instance would miss the secrets added to the first.

What may be secret is not written to the report at all: no parameter, and the configuration without its tokens, passwords or plugin settings. A sensitive setting comes only from its variable.

[Telemetry](@/reference/telemetry.md) and [Report directory](@/reference/report-directory.md) state the outcome.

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
- The vocabulary commands read no `SAURON_PLUGIN_*` variable and adds nothing to the mask.

## Event-driven run reporting {#adr-0025}

A run tells what happens as events on a bus that its outputs subscribe to, such as the lines on the error output and the report, so a new output does not change the run's code and masking and ordered delivery are written once.

### Context

`sauron run` says how it goes with one plain line per event that matters on the error output while it runs, and a closing line on the output when it ends ({{ <ref id="REQ-F-008" /> }}) ({{ <ref id="FEAT-02" /> }}). It writes its report to the report directory as it goes, and sets its exit status from what ran. Its scenarios run on several suites at once, some of them on the scenario runner's own goroutines, and a step learns facts of the engine, such as a workflow run's URL, while it still waits. No output may hold a secret ({{ <ref id="ADR-0024" /> }}).

A run has hundreds of scenarios, and only people read the run's `overview.yaml` while it goes.

### Decision

The execution service tells what happens in a run as events on a bus. The lines on the error output and the report directory each subscribe to it.

The report writer rewrites the run's `overview.yaml` when it has caught up with the run's events, and at the run's end, rather than on every event. It rewrites each changed scenario's files the same way, and also when that scenario finishes. The final files are the same.

{% <devlab.details summary="For engineers"> %}
The {{ <ref id="cmp.run.execution" /> }} publishes what happens as events on the plan's bus: the run starting; each scenario and step starting; a step's progress while it waits; a change to a scenario's engine facts; each step and scenario finishing; the run draining, being cancelled and finishing. The bus delivers each event to every subscriber, in one global order: the execution's own subscriber, the observers its request lists, one of which `run` sets to the printer of its lines, and the report writer. The run's publish masks the secrets in an event's error before the bus delivers it.
{% </devlab.details> %}

The Commands reference states the outcome under [`sauron run`](@/reference/commands.md#sauron-run).

### Alternatives considered

**The execution service calls the printer of the lines and the report writer directly:** every new output would change the run's code, and masking and ordered delivery would be repeated for each output.

**Rewriting the run's `overview.yaml` on every scenario's start and finish:** quadratic work on a subscriber the bus waits for. With 500 scenarios and a writer behind the run, it took 14.5 s where the rewrite on catching up takes 7.5 s.

### Consequences

- Events reach the subscribers one at a time, in one global order, so a subscriber needs no lock.
- The errors an event carries are masked with the command's secret mask as it holds them at that event, and still wrap the original error.
- The lines on the error output are a subscriber: a line for each event that matters, and a heartbeat after `--refresh` of silence ({{ <ref id="REQ-F-008.5" /> }}).
- The report writer is a subscriber: it rewrites the files the events change, so a run that stops leaves what it reached ({{ <ref id="ADR-0010" /> }}). The run's `overview.yaml` and each scenario's files may lag the events while the writer is behind, a scenario's files at most until it finishes; a writer that keeps up still rewrites them on nearly every change.
- The execution's final state is folded from the run's events, and the closing line from the printer's own count of the `ScenarioFinishedEvent` events.
- A step's engine facts reach the subscribers as `ScenarioEngineActivityChangedEvent`, which only the report writer handles: a workflow run's URL is in the scenario's `scenario.yaml` while the step that found it still waits on it.
- The observers are optional: the request lists none or more, and the other subscribers are always attached.
- Every planned scenario ends with one `ScenarioFinishedEvent`, a skipped one included, and the suite runner counts them to check that the scenario runner ran every scenario.

## A per-scenario report with its own traces and logs {#adr-0026}

A run records one trace per scenario and files every span and log line by its trace id, so concurrent scenarios do not interleave and each scenario's folder holds its own spans and log lines next to its overview.

### Context

Only `sauron run` records traces, with OpenTelemetry; `validate` and the vocabulary commands record none. Its log lines are ECS JSON on the error output, and it writes the report directory with one folder per scenario ({{ <ref id="ADR-0010" /> }}).

Scenarios in no group run in parallel, and several suites run at once in one process. A scenario's steps make HTTP requests and gRPC calls to plugins, and its cleanup runs after its last step. Before any scenario starts, the command has already parsed the feature files and started the plugins.

### Decision

`sauron run` records one trace per scenario, linked to the command's span. Under the scenario's span (`scenario <name>`) each step has a span (`step <text>`), never nested in the previous step's, and the HTTP requests and gRPC calls of a step and of the cleanup nest under them.

Every span and every log line is filed by its trace id: a scenario's trace id maps to the `traces.jsonl` and `logs.jsonl` of a scenario's folder; a span or a line of no open trace goes to the files at the report's root.

[Telemetry](@/reference/telemetry.md) and [Report directory](@/reference/report-directory.md) state the outcome.

### Alternatives considered

**One trace per run in one file at the report root:** concurrent scenarios would interleave in one large trace, and a scenario's folder should hold its own spans and log lines next to its overview.

### Consequences

- A scenario's folder holds the spans of its trace, its plugins' and its cleanup's among them, and the log lines that carry its `trace.id` ({{ <ref id="REQ-F-016.3" /> }}).
- The root's `traces.jsonl` holds the command's span, `discover`, `parse`, and whatever ended before the run started, the plugins' launch among it; its `logs.jsonl` holds the lines of no scenario's trace.
- A scenario's trace id is in its `scenario.yaml`, and the `ScenarioStartedEvent` event carries it.
- The scenario's span ends after its cleanup. A scenario that never started has no trace, and no telemetry files in its folder.
- Spans that end before the root's files open are held and written there first. Log lines written before then, such as a plugin's start-up, reach only the error output.
- Each span is written as one OTLP JSON line as it ends, not when the run ends.
- A telemetry file that cannot be written fails the run, as any report file does; the failure is not printed as a log line.

## Engine facts recorded as soon as known {#adr-0027}

Where a scenario ran in the engine is reported as soon as a step learns it and written once the report writer has caught up, so a run cancelled or killed during a step keeps the workflow run's id and URL to find and clean it up.

### Context

A scenario's steps change the repository and follow the engine: they push a branch, make a commit, open a merge request, and start or find workflow runs. A step that waits on a workflow run keeps checking until the scenario's context is done. The report's files are rewritten as the run goes, and a scenario's `scenario.yaml` says where it ran ({{ <ref id="ADR-0010" /> }}).

### Decision

A scenario's engine facts are reported as soon as a step changes them. Through the reporter the binding contract hands it, the integration tells the execution service everything known so far while or after a step changed it; the run sends an event that the scenario's engine facts changed, and the report writer rewrites that scenario's `scenario.yaml` as soon as it has caught up with the run's events. It writes them again once the step ends.

{% <devlab.details summary="For engineers"> %}
The integration binds a scenario's steps through the service layer's binding contract, which it implements; the execution service runs the scenarios and writes the report.
{% </devlab.details> %}

[Report directory](@/reference/report-directory.md) states the outcome.

### Alternatives considered

**Writing the facts only when the step ends:** a run cancelled or killed in the middle of a step would lose the workflow run's id and URL, which are needed to find it and clean it up.

### Consequences

- A workflow run's URL is in the scenario's `scenario.yaml` while the step that found it still waits on it, once the report writer has caught up.
- Each fact is left out until a step learns it: `branch`, `commit`, `commitMessage` (the first line of the message Sauron wrote) and `commitUrl` (the commit's page on the Git host), `mergeRequest` (`id`, `url`), `gitEvent` (`push` or `merge_request`) and `gitEventDate`, and `workflow`, every workflow run the scenario started or found, in order, each with its `id` and `url`.
- Reporting the facts returns nothing, so a report never fails a scenario.
- The event changes only the scenario's `scenario.yaml`: not its `bdd.txt`, nor the run's `overview.yaml`.
- No other subscriber reads the event, so the lines on the error output show none of these facts.

## Telemetry stays local: no network export {#adr-0028}

A run writes its spans only to the report's files, and to the error output on request, because the report already holds every span and network export would add configuration, credentials and a collector to reach.

### Context

`sauron run` records OpenTelemetry spans: the command's, one trace per scenario with a span per step, and a span for each HTTP request and gRPC call ({{ <ref id="ADR-0026" /> }}). The spans are masked before they are written ({{ <ref id="ADR-0024" /> }}). OpenTelemetry defines environment variables that choose an exporter (`OTEL_TRACES_EXPORTER`), where it sends spans and how, and how spans are sampled.

### Decision

Sauron exports no span over the network. `run` writes every span to the report's `traces.jsonl` files, and also to the error output when `OTEL_TRACES_EXPORTER` is `console`. No network exporter exists in the CLI.

[Telemetry](@/reference/telemetry.md) states the outcome.

### Alternatives considered

**Exporting spans with the OTLP exporters:** the report directory already holds every span, and network export adds configuration, credentials, a collector to reach and dependencies to a CLI that runs inside CI.

### Consequences

- Sauron reads none of OpenTelemetry's exporter endpoint, header or protocol variables.
- Any other value of `OTEL_TRACES_EXPORTER` (`otlp`, `none`, an unknown name) is ignored, with no error and no warning: the spans go to the files only.
- Every span is recorded: `OTEL_TRACES_SAMPLER` and `OTEL_TRACES_SAMPLER_ARG` are ignored.
- `validate` and the vocabulary commands record no span and read no `OTEL_*` variable.
- Plugins get none of Sauron's environment, `OTEL_*` included; their spans come back to Sauron and go where Sauron's go ({{ <ref id="ADR-0008" /> }}).
- With `console`, each span is one OTLP JSON line on the error output, masked as in the files and written as log lines are.
- The `traces.jsonl` files are OTLP JSON Lines, one span per line with its resource and scope, ids in hex, as a collector reads them. Sauron sends them nowhere.

## A scenario that a drain or a cancel keeps from starting ends cancelled, with the cause {#adr-0037}

A scenario that never starts because its run was drained or cancelled ends `CANCELLED`, as the scenarios the cancel interrupts do, and carries the error that says which of the two stopped it, so one stop reads as one outcome.

### Context

{{ <ref id="ADR-0023" /> }} drained a run on the first SIGINT and cancelled it on the second, or on a SIGTERM, and {{ <ref id="ADR-0022" /> }} gives each scenario one of the run's slots before it starts. Both records ended a scenario that had not started as skipped, while a scenario the cancel interrupts ends `CANCELLED`, so the report and the history recorded two outcomes for one stop.

### Decision

This record sets one rule of {{ <ref id="ADR-0022" /> }} and of {{ <ref id="ADR-0023" /> }}, which now state it: the outcome of a scenario that never started. Every other rule of the two records holds. {{ <ref id="ADR-0023" /> }} no longer drains on any signal, so only its cancel keeps a scenario from starting; the rule for a drained scenario stays for the reports and histories written while a signal drained.

- **A scenario that a drain or a cancel keeps from starting ends `CANCELLED`.** It still runs nothing: the scenario runner is not called and no hook runs.
- **A drained one keeps the reason `DRAINED`,** and one a drain reached first keeps it when a cancel follows.
- **Each carries an error that names the cause:** `runner: run drained` after a drain, one that starts with `runner: run cancelled` after a cancel. The report and the history record it as a scenario's error is recorded.

[Signals](@/reference/commands.md#signals), [Report directory](@/reference/report-directory.md#scenario-yaml) and [Cancel and kill](@/concepts/architecture/sauron-cli/drain-and-cancel.md) state the outcome.

### Alternatives considered

**Keep them skipped:** the report and the history keep two outcomes for one stop.

**Record no error for a drained scenario,** its reason alone saying why: a scenario that a cancel kept from starting has no reason and is told by its error, and the two are recorded alike.

The other alternatives of {{ <ref id="ADR-0022" /> }} and {{ <ref id="ADR-0023" /> }} stand.

### Consequences

- A drained or cancelled run counts its scenarios that never started under `CANCELLED` in the report and the history; a report that counted them under `SKIPPED` before reads differently from one written now.
- The outcome no longer tells a scenario that never started from one that was interrupted.
- Every such scenario has an error, so the report holds one for a scenario that did nothing wrong.
- This record changes neither the cancel nor the cleanup of {{ <ref id="ADR-0023" /> }}, nor the slots of {{ <ref id="ADR-0022" /> }}.
