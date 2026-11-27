+++
title = "Decisions"
description = "The system decisions: the ones that shape Sauron as a whole, its product contracts, the boundaries between its containers and the rules every part follows."
weight = 3
sort_by = "weight"
template = "docs.html"
aliases = ["decisions/adr-0001/", "decisions/adr-0002/", "decisions/adr-0003/", "decisions/adr-0004/", "decisions/adr-0005/", "decisions/adr-0011/", "decisions/adr-0015/", "decisions/adr-0018/", "decisions/adr-0019/", "decisions/adr-0021/", "decisions/adr-0022/", "decisions/system/"]

[extra]
kind = "adr"
audience = ["operator", "developer", "plugin-author", "security"]
level = "detail"

[[extra.records]]
id = "ADR-0001"
status = "accepted"
date = "2026-11-18"
dated_by = "commit"
supersedes = []
rules = ["cli/CONSTITUTION.md#language-and-binding"]
requirements = ["REQ-F-001"]
elements = ["ctx.scenarioauthor", "cmp.int.vocabulary", "cmp.int.catalog", "cmp.int.runtime"]

[[extra.records]]
id = "ADR-0002"
status = "accepted"
date = "2026-11-22"
dated_by = "commit"
supersedes = []
rules = ["README.md#modules", "CONSTITUTION.md#where-code-lives"]
elements = ["ctr.cli", "ctr.plugin", "cmp.sdk.protocol"]

[[extra.records]]
id = "ADR-0003"
status = "accepted"
date = "2026-11-22"
dated_by = "commit"
supersedes = []
rules = ["cli/CONSTITUTION.md#language-and-binding"]
requirements = ["REQ-F-003", "REQ-F-004", "REQ-F-010"]
elements = ["cmp.run.config", "cmp.int.providers", "cmp.run.execution"]

[[extra.records]]
id = "ADR-0004"
status = "accepted"
date = "2026-11-22"
dated_by = "commit"
supersedes = []
rules = ["plugin-sdk/README.md#protocol", "cli/README.md#plugins-internalintegrationplugin", "CONSTITUTION.md#where-code-lives"]
requirements = ["REQ-F-007", "NFR-MNT-001"]
elements = ["ctr.plugin", "cmp.host.launcher", "cmp.host.client", "cmp.host.registry", "cmp.sdk.protocol", "cmp.sdk.api"]

[[extra.records]]
id = "ADR-0005"
status = "accepted"
date = "2026-11-26"
dated_by = "commit"
supersedes = []
rules = ["plugin-sdk/README.md#protocol", "cli/CONSTITUTION.md#wiring"]
requirements = ["REQ-F-007"]
elements = ["cmp.host.registry", "cmp.host.client", "cmp.sdk.protocol", "cmp.sdk.extension"]

[[extra.records]]
id = "ADR-0011"
status = "accepted"
date = "2026-11-24"
dated_by = "commit"
supersedes = []
rules = []
requirements = ["REQ-F-008", "REQ-F-014"]
elements = ["ctr.report", "cmp.run.cmd", "cmp.run.execution"]

[[extra.records]]
id = "ADR-0015"
status = "accepted"
date = "2026-11-22"
dated_by = "commit"
supersedes = []
rules = ["cli/README.md#plugins-internalintegrationplugin", "plugin-sdk/README.md#protocol"]
requirements = ["NFR-SEC-003", "NFR-OBS-001", "REQ-F-016"]
elements = ["cmp.host.launcher", "cmp.host.relay", "cmp.host.logger", "ctr.plugin"]

[[extra.records]]
id = "ADR-0018"
status = "accepted"
date = "2026-11-22"
dated_by = "commit"
supersedes = []
rules = ["cli/CONSTITUTION.md#layering-and-dependencies"]
requirements = ["REQ-F-012"]
elements = ["ctr.vocabulary", "cmp.run.cmd", "cmp.run.usecase"]

[[extra.records]]
id = "ADR-0019"
status = "accepted"
date = "2026-11-22"
dated_by = "commit"
supersedes = []
rules = ["cli/CONSTITUTION.md#configuration"]
requirements = ["REQ-F-007", "REQ-F-011"]
elements = ["cmp.run.config", "cmp.int.runtime", "cmp.host.registry", "cmp.sdk.expression"]

[[extra.records]]
id = "ADR-0021"
status = "accepted"
date = "2026-11-22"
dated_by = "commit"
supersedes = []
rules = ["cli/CONSTITUTION.md#configuration"]
requirements = ["REQ-F-011", "REQ-F-012", "REQ-F-013"]
elements = ["cmp.run.config", "cmp.run.cmd"]

[[extra.records]]
id = "ADR-0022"
status = "accepted"
date = "2026-11-18"
dated_by = "commit"
supersedes = []
rules = ["CONSTITUTION.md#tooling-and-ci", "cli/README.md#commands", "cli/README.md#ci"]
requirements = ["NFR-PRT-001", "NFR-SUP-001"]
elements = ["ctr.cli", "cmp.run.main", "cmp.run.cmd"]

[[extra.records]]
id = "ADR-0026"
status = "accepted"
date = "2026-11-18"
dated_by = "commit"
supersedes = []
rules = ["cli/CONSTITUTION.md#language-and-binding", "cli/CONSTITUTION.md#layering-and-dependencies", "cli/README.md#service-layer-internalservice"]
requirements = ["REQ-F-001", "REQ-F-008"]
elements = ["ctx.scenarioauthor", "cmp.run.discovery", "cmp.run.execution"]
+++

This page holds the system decisions. Each section below is one decision record: its status and date, its context, the decision, the alternatives considered and its consequences. The decisions that shape how the Sauron CLI works inside are on [Design decisions](@/architecture/containers/sauron-cli/design-decisions.md).

## A built-in vocabulary, extended only by plugins {#adr-0001}

Scenarios use only the sentences Sauron or a declared plugin declares, and their authors write no step definitions, so every scenario speaks one language and can move between engines.

### Context

Sauron tests CI workflows on GitHub, GitLab and Argo Workflows with scenarios written in Gherkin ({{ <ref id="ADR-0026" /> }}). The {{ <ref id="ctx.scenarioauthor" /> }} writes the feature files; the operator writes the configuration that names the repository and the engine they run against.

Gherkin gives a step no meaning of its own. Something must turn each step's text into a typed call, to a Git host, an engine, a built-in tool or a plugin's operation, and check the values the step writes. In Sauron that is the binder: it captures each value, fills its dynamic values, converts it to its type and calls what the sentence is bound to.

A sentence is declared as an expression: words and typed placeholders, such as `job "{string}" should take at most {duration}`. The sentence decides whether a value is quoted, and its placeholder's type decides which values it takes.

### Decision

The vocabulary is closed. A step is one of the sentences Sauron declares in its core table or one that a declared plugin declares ({{ <ref id="ADR-0004" /> }}), and nothing else: a scenario's author adds no sentence and writes no step definition. Each sentence is declared once, and only Sauron binds it. Every core sentence carries a keyword, a description and an example; a plugin's sentence may come without a description or an example, and then shows empty in `sauron vocabulary`, and Sauron gives it the keyword `Then`.

Concepts states the outcome in its [Glossary](@/introduction/concepts.md#glossary), and Writing scenarios under [The language](@/use/writing-scenarios.md#the-language); the rules are in the CLI CONSTITUTION's [Language and binding](https://github.com/Delfimarime/sauron/blob/main/cli/CONSTITUTION.md#language-and-binding).

### Alternatives considered

**Authors write their own step definitions** (Go code): each team would grow its own dialect, so scenarios would no longer be one language and could not move between engines. Step code would also need maintaining and reviewing.

### Consequences

- `sauron vocabulary` lists every sentence a scenario can use with the configured repository, engine and plugins, Sauron's own each with its example ({{ <ref id="FEAT-04" /> }}) ({{ <ref id="REQ-F-012.1" /> }}).
- A step that no sentence matches errors its scenario as not implemented: the scenario's status is `Undefined` and the command fails ({{ <ref id="REQ-F-001.1" /> }}). `sauron validate` does not report such a step.
- A value is checked against its placeholder's type before the step acts, and a value that is not valid fails the step, naming its placeholder ({{ <ref id="REQ-F-001.2" /> }}).
- The {{ <ref id="cmp.int.catalog" /> }} is the one list of sentences that `run`, `validate` and `vocabulary` read: the core table first, then each plugin's sentences. A text declared twice, by the core and a plugin, is rejected, naming both sources.
- A scenario never names its engine or its repository: the same step is bound to whatever the configuration selects ({{ <ref id="ADR-0003" /> }}).
- Sauron's own sentences use built-in placeholders only; a type the configuration defines serves a plugin's sentences ({{ <ref id="ADR-0019" /> }}).
- Each core sentence's example must parse as that sentence, bind and convert, and match no other sentence, a plugin's included. The CLI's tests enforce it.

## A separate plugin SDK, versioned on its own {#adr-0002}

The plugin SDK is a module of its own, with its own version, apart from the CLI and the black-box tests, so plugin authors never import the whole CLI and its dependencies.

### Context

Sauron is a binary, `sauron`, and an extension point. A plugin is a separate binary that adds sentences: Sauron starts it and calls it over gRPC ({{ <ref id="ctr.plugin" /> }}). Some code is needed on both sides of that call: the handshake, the generated gRPC code, the codec, trace propagation, which Go type each parameter type delivers and how a table is read. A plugin author also needs what an operation receives and returns.

Sauron is also tested from the outside: a test runs the built binary and checks its output, its exit status and its report, as a user would.

### Decision

Sauron's source tree holds three independent Go modules, each with its own README and CONSTITUTION: `cli`, the `sauron` binary; `plugin-sdk`, what a plugin author imports and what Sauron and a plugin agree on ({{ <ref id="cmp.sdk.protocol" /> }}); and `integration-test`, the black-box tests. `cli` depends on `plugin-sdk`, never the reverse, and `integration-test` imports neither.

The root README states the modules under [Modules](https://github.com/Delfimarime/sauron/blob/main/README.md#modules), and the root CONSTITUTION where code goes under [Where code lives](https://github.com/Delfimarime/sauron/blob/main/CONSTITUTION.md#where-code-lives).

### Alternatives considered

**One module:** plugin authors would import the whole CLI and its dependencies. The SDK needs its own version and compatibility promise, and the black-box tests must not import the code they test.

### Consequences

- Code goes where the first matching rule puts it: what a plugin author calls or receives is public in `plugin-sdk`; what host and plugin must both agree on is in `plugin-sdk`, under `internal` unless `cli` must call it; everything else is in `cli/internal`, turning step text into values and all provider machinery included.
- The client stays with the host: the SDK ships the shared wire and the plugin's server, and Sauron's client and factory live in `cli`.
- `cli` has no public package. Nothing outside Sauron imports the CLI; a public library with no Sauron concept goes in `plugin-sdk/pkg`.
- `cli/go.mod` commits a `replace` of `plugin-sdk` by `../plugin-sdk`, because `go.work` is git-ignored. The CLI builds against the sibling SDK, so `go install` of the CLI at a version does not work; `make cli/build` is the build.
- The SDK has its own version, the `version` in `plugin-sdk/package.json`. A release is the Git tag `plugin-sdk/vX.Y.Z`, and a plugin requires the module at that version.
- `integration-test` runs the binary that `make cli/build` produces, unless `SAURON_BINARY` names another, so it tests what a user runs.
- CI calls one workflow per module. A change to `plugin-sdk/` runs all three; a change to `cli/` or `integration-test/` runs the CLI's workflow, then the integration tests on the binary it built.
- No binary links a test dependency: the test library stays in tests and mock packages, and the scenario runner is never linked into a plugin binary. Lint rules enforce both in `cli` and `plugin-sdk`.

## Environment-neutral scenarios: the configuration chooses where and how {#adr-0003}

The configuration, never the scenario, sets the repository, the engine, the timeouts and the cleanup, so one scenario runs on another engine or repository and the timings stay with the operator.

### Context

A scenario changes one repository, on GitLab or GitHub, and asserts on one engine: the repository's own CI or Argo Workflows. The providers do not support the same sentences: GitHub has no job artifacts, GitLab no workflow artifacts, and Argo no `CANCELED` and no artifact downloads.

Many steps wait: for a workflow to be triggered, for a status, for a job to finish. A contract method sets no timeout of its own; Sauron hands it the scenario's context as it is, and a waiting method keeps checking until that context is done.

What a scenario leaves behind is real: branches, merge requests, pipelines, workflow runs and Argo workflows on the Git host and the engine.

### Decision

The configuration says where and how a scenario runs; the scenario says only what it does and what it asserts. The configuration names the one repository and the engines, and which engine runs: the one `--engine` names, else the one marked `default: true`, else the repository's own CI. It sets `execution.scenario_timeout` (30 minutes by default), how often a waiting step probes (`execution.poll`), how long a package or image step waits for its registry (`registries.<x>.pull_wait`) and whether the merge requests a scenario opened are closed after it (`execution.post_execution_cleanup.enabled`).

There is no `within`. How long a workflow or a job may take is the scenario's to assert, with `should take at most`.

Configuration reference states the outcome under [Configuration](@/use/configuration.md#configuration), and Writing scenarios under [The language](@/use/writing-scenarios.md#the-language) (Engines and timing); the rule that timeouts belong to the scenario is in the CLI CONSTITUTION's [Language and binding](https://github.com/Delfimarime/sauron/blob/main/cli/CONSTITUTION.md#language-and-binding).

### Alternatives considered

**Scenarios name the repository, the engine and their own timeouts** (a `within` clause): the same scenario could not run against another engine or repository, and timings depend on the environment, so they belong to the operator.

### Consequences

- The same feature file runs on another engine with no edit, by `--engine` or the default ({{ <ref id="REQ-F-004.1" /> }}). A Git-only sentence fails on an engine that is not the repository's own CI, and `sauron validate` reports it beforehand.
- No contract method sets a deadline of its own. A waiting sentence of the repository or the engine waits up to the scenario's timeout, probing at the configured interval, and `no workflow should be triggered` waits out the rest of it before it passes.
- A scenario that runs out of time ends as timed out, and its cleanup still runs ({{ <ref id="REQ-F-010.5" /> }}).
- The cleanup always happens, whatever the outcome: new branches are deleted and unfinished runs are cancelled or stopped. Merge requests are closed only while `post_execution_cleanup.enabled` is true, its default, and one a scenario names with `the merge request {int} is open` never is. A commit on an existing branch is never undone.
- Two other limits are set in the configuration. A download's stall timeouts (`http.download.connect_timeout`, `read_timeout`) each bound one attempt, never the step. `registries.<x>.pull_wait` (1m by default for each registry; 0 checks once) bounds how long `should exist` and `is downloaded as` wait while the registry answers "not found" or fails in a way another attempt may not meet. The scenario's timeout still wins over both.
- A scenario holds no address, credential, timeout or cleanup setting. A value that changes from one `sauron run` to the next is a parameter, given with `--parameter` or `SAURON_PARAMETER_<NAME>`, which the configuration file cannot hold.

## A gRPC-based plugin system {#adr-0004}

Plugins are separate programs that Sauron starts and calls over gRPC to add sentences, so a plugin crash cannot take Sauron down and the contract is typed, versioned and language-neutral.

### Context

The closed vocabulary ({{ <ref id="ADR-0001" /> }}) holds Sauron's own sentences: those of the repository, the engines and the built-in tools. A check of any other system needs sentences that Sauron does not have, written by a {{ <ref id="ctx.pluginauthor" /> }}.

### Decision

An extension runs out of process. A plugin declares sentences and serves one operation for each: it adds sentences to the vocabulary and is not a provider. A plugin is a separate binary built with `plugin-sdk`, which Sauron starts as a child process and talks to over gRPC; it is configured the way Terraform configures a provider.

{% <devlab.details summary="For engineers: where the shared code lives"> %}
Sauron is three Go modules. `cli` builds the `sauron` binary and depends on `plugin-sdk`, never the reverse. The root CONSTITUTION puts in `plugin-sdk` what a plugin author calls and what host and plugin must both agree on: the wire, the handshake, trace propagation and which Go type each parameter type delivers.

The protocol, the generated gRPC code and the codec live in `plugin-sdk`; Sauron's client stays in the CLI.
{% </devlab.details> %}

Concepts states the outcome in its [Glossary](@/introduction/concepts.md#glossary), The plugin contract under [Protocol](@/extend/plugin-contract.md#protocol) and the CLI README under [Plugins](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#plugins-internalintegrationplugin); the root CONSTITUTION's [Where code lives](https://github.com/Delfimarime/sauron/blob/main/CONSTITUTION.md#where-code-lives) places the shared code.

### Alternatives considered

**Go's `plugin` package:** a crash takes Sauron down, and the toolchain and dependency versions must match exactly.

**One script run per step:** there would be no typed contract and no state between calls.

gRPC to a child process gives a language-neutral contract, process isolation and a versioned handshake.

### Consequences

- Every plugin is declared by name in the configuration, with its `file` ({{ <ref id="FEAT-05" /> }}). A file that does not exist or is not executable fails every command that launches the plugins, naming the plugin; every launch failure is reported, in name order.
- A plugin's sentences appear in the vocabulary with the keyword `Then` and the plugin's name as their source ({{ <ref id="REQ-F-007.1" /> }}): a plugin checks, it does not act.
- A matching step calls the operation by its full gRPC path, with each value converted to its type, the scenario's values and files, and its Git ref and workflow run when recorded ({{ <ref id="REQ-F-007.2" /> }}). A plugin changes the scenario's values and files only through the changes its response carries, applied before the step ends ({{ <ref id="REQ-F-007.3" /> }}). Files travel by path, never by content.
- A plugin process gets none of Sauron's environment and none of its HTTP transport: it has its own network and whatever its settings give it.
- The wire is the protobuf contract of the SDK, [extension.proto](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/api/sauron/extension/v1/extension.proto). A plugin of another protocol version is refused at the handshake, and Sauron refuses the same settings schema from a plugin written in another language as the SDK would.
- The generated gRPC code is committed; the SDK's CI generates it again and fails on any difference ({{ <ref id="NFR-MNT-001.1" /> }}).
- The plugin host never imports the providers' contracts or `builtin`, which holds the providers and the built-in tools. The CLI's lint rules enforce it: extensions are not providers.

## Plugins declare their sentences and settings before they are configured {#adr-0005}

A plugin declares its sentences and the schema of its settings before it gets any, and Sauron checks the settings, so they are checked without configuring the plugin and errors come early and alike.

### Context

Three commands launch every declared plugin: `run`, `validate` and `vocabulary` ({{ <ref id="FEAT-05" /> }}). Each needs the plugins' sentences. Only `run` executes scenarios; `validate` and `vocabulary` call no Git host or engine and need no credentials ({{ <ref id="ADR-0021" /> }}).

A plugin's settings come from the configuration and from `SAURON_PLUGIN_<NAME>_<PATH>` variables. A sensitive setting comes only from its variable, and its value is added to the command's mask.

### Decision

After the handshake Sauron reads a plugin's sentences and the schema of its settings, sending none. The run and validate commands check the settings against that schema; only a run configures the plugin.

The calls follow one order, as Terraform reads a provider's schema before it configures it:

1. After the handshake, Sauron calls `Capabilities`, which returns the sentences and the schema with no settings sent. `run`, `validate` and `vocabulary` all do this.
2. Once every plugin has launched, `run` and `validate` check each plugin's settings against its schema, with no call to the plugin. `vocabulary` checks none.
3. Only `run` calls `Configure`, once per plugin and before any scenario, with the checked settings and the trace broker ID.

{% <devlab.details summary="For engineers: the calls of the protocol"> %}
A plugin's `Factory` declares its sentences (`Capabilities`) and the schema of its settings (`Schema`), both static, and builds the extension from the settings (`New`). The protocol has moved these calls before: version 3 moved the sentences before `Configure`, and version 5, the current one, added the schema to the `Capabilities` response.
{% </devlab.details> %}

The plugin contract states the order under [Protocol](@/extend/plugin-contract.md#protocol), Configuration reference what each command does under [Configuration](@/use/configuration.md#configuration) (`plugins`), and the CLI CONSTITUTION's [Wiring](https://github.com/Delfimarime/sauron/blob/main/cli/CONSTITUTION.md#wiring) which command's graph configures and which checks no setting. Building a plugin gives the reason for the first step under [A minimal plugin](@/extend/building-a-plugin.md#a-minimal-plugin): the sentences are static, the same whatever the settings, so Sauron reads them before it sends any.

### Alternatives considered

**Each plugin validates its own settings inside `Configure`:** `validate` could not check settings without configuring the plugin, and errors would come late and differ from plugin to plugin.

`vocabulary` checks no settings so that it works without them.

### Consequences

- A plugin's sentences never depend on its settings. `New` receives the settings only when Sauron runs scenarios.
- A wrong setting fails the start before any feature file is read, and every failure is reported, naming paths, types and variables but never a value. A key the schema does not declare fails `sauron validate` with `plugin "vault": settings: auth.tokn: unknown attribute` ({{ <ref id="REQ-F-007.4" /> }}).
- `validate` checks the settings without credentials: a required sensitive setting may be absent there, and every other check is `run`'s. It launches every declared plugin to read its sentences and the schema of its settings, so the plugin binaries must be there. It never calls `Configure`, so no plugin builds its extension.
- `vocabulary` reads no `SAURON_PLUGIN_*` variable, adds nothing to the mask and sends no settings, so a setting a plugin would refuse, or a stale variable, does not stop it.
- A plugin that refuses its settings in `Configure` fails `run` at once, naming the plugin, before any scenario runs ({{ <ref id="REQ-F-007.6" /> }}).
- A plugin's operations answer `FailedPrecondition` until `Configure` has succeeded, and a plugin sends no spans before it: its launch is not traced by the plugin.
- A schema that breaks the SDK's rules fails the launch in every command, `vocabulary` included, naming the plugin.

## Results for scripts in a versioned report directory {#adr-0011}

Every run writes a report directory of versioned files for programs to read, because the printed table changes with the terminal and is for people, while versioned files evolve without breaking scripts.

### Context

`sauron run` ({{ <ref id="FEAT-01" /> }}) shows its progress as a table on the error output and, at the end, prints the table of every scenario that finished, the failures and the totals. The progress changes with `--progress` and with the terminal: one mode redraws the table in place, another appends rows to it.

Scenarios in no group run in parallel, each with its own trace, and a signal can drain or cancel a run, or kill the process, before the run ends.

### Decision

The report directory is what a program reads, and every run writes one: `<report-dir>` is a required argument of `run`. Its overviews declare an `apiVersion` and a `kind`. What the command prints is for people; scripts read the report's `overview.yaml`.

Report and telemetry states the outcome under [Report directory](@/use/report-and-telemetry.md#report-directory), and Commands reference under [Commands and flags](@/use/commands.md#commands-and-flags).

### Alternatives considered

**Scripts parse the printed output:** the table changes with the terminal and the progress mode and is written for people, whereas versioned files (`apiVersion` and `kind`) can evolve without breaking scripts.

### Consequences

- A script reads one file. The run's `overview.yaml` holds the status, the verdict and every scenario with its outcome.
- What `run` prints is for people and never has colour ({{ <ref id="REQ-F-008.6" /> }}): a table, the failures and the totals, then `Report: <report-dir>`.
- The files are rewritten as the run goes, so a run that stops leaves what it reached. The run's `status` is `running` until the run ends, then `finished`.
- Each scenario's evidence is in a folder of its own: its overview, its steps as written, its logs and its traces.
- Every run needs a folder it can write to. `run` refuses an empty `<report-dir>` and a folder that is not empty.
- The report can fail a run. A file that cannot be written makes the verdict `failed`, and changes no scenario's outcome.

## Plugins are isolated from Sauron's secrets {#adr-0015}

A plugin starts with none of Sauron's environment, so it never receives Sauron's tokens, and its telemetry comes back through Sauron, so its spans are masked and filed in the scenario's folder.

### Context

A plugin is a separate binary built with the SDK; Sauron starts it and talks to it over gRPC ({{ <ref id="FEAT-05" /> }}). Sauron's environment can hold its tokens, such as `SAURON_REPOSITORY_TOKEN`, and OpenTelemetry's `OTEL_*` variables.

Sauron writes its log lines as ECS JSON, masked, and in `run` files every span and log line by its trace id, in the folder of the scenario whose trace it carries ({{ <ref id="ADR-0013" /> }}). A plugin's operations run inside a scenario's step.

### Decision

The launcher starts a plugin binary with none of Sauron's environment, `OTEL_*` included. A value reaches the plugin only as a setting, sent with `Configure`.

A plugin's telemetry comes back through Sauron.

{% <devlab.details summary="For engineers: how spans and log lines come back"> %}
In `Configure`, Sauron serves the OTLP `TraceService` on a broker ID and sends that ID; the plugin continues the trace from each call's `traceparent` and sends its spans there, and Sauron ends each on its own span processors, as if it had ended in Sauron. The lines the plugin host parses from the plugin's stderr are written as entries of Sauron's logger.
{% </devlab.details> %}

The CLI README states the outcome under [Plugins](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#plugins-internalintegrationplugin), Report and telemetry under [Telemetry](@/use/report-and-telemetry.md#telemetry), and The plugin contract the plugin's half under [Protocol](@/extend/plugin-contract.md#protocol).

### Alternatives considered

**Plugins inherit Sauron's environment:** they would receive its tokens.

**Plugins export their own spans:** each would need an exporter and its configuration, and its spans would be neither masked nor filed in the scenario's folder.

### Consequences

- A plugin cannot read Sauron's tokens from its environment ({{ <ref id="NFR-SEC-003.1" /> }}). What it needs comes as settings: from the configuration, or from a `SAURON_PLUGIN_<NAME>_<PATH>` variable that Sauron reads and resolves against the plugin's schema.
- A span a plugin records during a step is in that scenario's `traces.jsonl`, in the scenario's trace ({{ <ref id="REQ-F-016.4" /> }}), and on the error output with Sauron's own when `OTEL_TRACES_EXPORTER` is `console`.
- A plugin sends no span before `Configure`, so its launch is not traced by it. Its exporter sends each span as it ends, with no retries.
- A line an operation logs with `extension.Logger(ctx)` carries the call's trace id and lands in that scenario's `logs.jsonl` ({{ <ref id="NFR-OBS-001.2" /> }}), at `log.level` and masked; a line with no trace id goes to the run's. Plugins get no level setting.
- The logger names a plugin's lines `plugin.<name>.<binary>` and the plugin host's own `plugin.<name>`. A line that is not a JSON log line is logged whole, as its message.
- Once the plugin serves, Sauron discards anything else the plugin writes to its error output: only `extension.Logger` still reaches Sauron.
- The lines of a plugin's start-up come before the run, so they reach only the error output.

## A discoverable vocabulary: a versioned document and a self-contained page {#adr-0018}

The vocabulary is a versioned document with a schema, for editors and other tools, and one page that holds that document, so it works offline and as a CI artifact.

### Context

What a scenario can say depends on the configuration. The Git-only sentences are left out when the engine is not the repository's own CI, every declared plugin adds its sentences, and the configuration defines custom placeholder types. `sauron vocabulary` shows the result: the sentences, every placeholder type and the dynamic values ({{ <ref id="FEAT-04" /> }}).

The documentation site generates its four vocabulary documents with the command.

### Decision

The vocabulary is one document in two forms. The `Vocabulary` document, in JSON or YAML, declares an `apiVersion` and a `kind`, and each `apiVersion` has its JSON Schema in a directory of its own. The page is one HTML file with its CSS, its script and the document inside, and it loads nothing from anywhere else.

Commands reference states the outcome under [The vocabulary](@/use/commands.md#the-vocabulary), and Language reference under [The vocabulary document](@/use/language-reference.md#the-vocabulary-document); the CLI CONSTITUTION's [Layering and dependencies](https://github.com/Delfimarime/sauron/blob/main/cli/CONSTITUTION.md#layering-and-dependencies) holds the page's rule.

### Alternatives considered

**Documentation pages only:** editors and other tools need a machine-readable form with a schema.

**A page that loads the document from a server:** the page must work offline and as a CI artifact, so it embeds the document.

### Consequences

- A new format gets a new `apiVersion` and directory. The tests validate the command's output against the schema, which allows no extra keys, and a golden sample guards it; a change to the format changes both.
- The document's order is fixed: types by name, dynamic values by path, sentences by keyword, then text, then source. Every key is always written, except a sentence's `block` and a plugin table's `columns`.
- The dynamic values are generated from the template data a scenario has, not written by hand.
- The document names the CLI's version and commit, the repository's kind and the engine. The documentation site commits none of what it generates, because the documents carry the commit hash.
- The page works with nothing but the file: no CDN and no web fonts. It follows the system's light or dark theme, shows a notice without JavaScript, and offers the document as `vocabulary.json` and `vocabulary.yaml`, generated in the page. A test checks the page holds no external reference.
- Without a file, the page is served on `--addr`, by default on the loopback interface and a free port; the server answers only `GET /`.
- The command calls no Git host or engine and needs no credentials. It launches the plugins only to read their sentences, so it checks no setting.

## Custom types belong to the configuration {#adr-0019}

Custom placeholder types are defined only in the configuration, never by a plugin, so no two plugins define one name differently and types resolve before any plugin is configured.

### Context

A plugin's sentence may take a value narrower than a built-in type allows: an environment that is one of `dev`, `staging` and `prod`, or a number of replicas from 1 to 5. A plugin runs in a process of its own ({{ <ref id="ADR-0004" /> }}) and cannot see Sauron's configuration.

### Decision

Custom types come only from the configuration, under `types`, and Sauron, the host, resolves them when the sources declare their sentences. A plugin never defines one.

A type is a subset of JSON Schema for one simple type. `type` is `string`, `integer`, `number` or `boolean`; `format`, `enum`, `description` and `examples` apply to any type, `pattern`, `minLength` and `maxLength` to a string, and the four bounds to a number or an integer. Any other keyword is an error.

{% <devlab.details summary="For engineers: how a declaration names a custom type"> %}
Sauron and the plugins read sentences with the same lexer, {{ <ref id="cmp.sdk.expression" /> }}: an unknown lowercase identifier in a declaration, such as `{environment}`, parses as a custom placeholder whose Go type is not known.
{% </devlab.details> %}

The CLI CONSTITUTION states the rule under [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/CONSTITUTION.md#configuration); Configuration reference gives the keywords under [Configuration](@/use/configuration.md#configuration) (`types`), and Building a plugin what a plugin author writes under [Custom placeholders](@/extend/building-a-plugin.md#custom-placeholders).

### Alternatives considered

**Plugins define their own types:** two plugins could define one name differently, and types must resolve before any plugin is configured, so that `validate` works without credentials.

### Consequences

- A plugin's sentence names the type as `{<name>}` (`the service is deployed to {environment}`). Its operation's parameter must take the value of `{string}`, `{int}`, `{float}` or `{bool}`, since only Sauron knows which, and it receives the base value: a string, an int64, a float64 or a bool.
- A value is checked against its type once its dynamic values are filled, before the plugin is called, and a value the type refuses fails the step, naming the placeholder. `sauron validate` reports a refused literal value beforehand ({{ <ref id="REQ-F-011.5" /> }}).
- A plugin's sentence that names a type the configuration does not define fails every command that launches the plugins, `validate` included, naming the plugin and the sentence.
- Sauron's own sentences use built-in placeholders only.
- The vocabulary lists the configuration's custom types beside the built-in ones, each with its schema; the page tags them "from the configuration".
- A type is declared in the file or with `--set types.<name>.<keyword>=<value>`. An environment variable cannot declare one: it overrides only keys the file or the defaults already have.
- The keywords are checked when the configuration loads: a `pattern` must compile, bounds must leave a value, and each `enum` and `examples` value must be one the type takes.

## A versioned, strict configuration {#adr-0021}

The configuration file declares its version and is decoded strictly, so a typo fails instead of falling back to a default and the format can change without breaking files.

### Context

The operator writes the configuration file. `run`, `validate` and `vocabulary` each load the configuration once, before anything else starts, from that file (`--config`), the `SAURON_` environment variables and `--set`; `version` loads none.

Environment variables and `--set` values are text by nature, while the file is YAML, whose values have types of their own.

Only `run` calls a Git host or an engine. `validate` checks feature files and `vocabulary` lists sentences; neither calls a service. The credentials are the repository's token and the secrets of the `http.servers` entries; an engine's token is optional.

### Decision

- **The file is versioned.** It opens with `apiVersion: sauron.delfimarime.github.io/v1alpha1` and `kind: Configuration`, and every setting goes under `spec`.
- **File values are decoded strictly; only text is parsed.** A value in the file must have the YAML type its key declares, and nothing is converted. Environment and `--set` text is parsed to the key's type.
- **Loading checks the structure only.** What a command needs beyond it is a requirement the command declares when it loads the configuration: `run` declares the credentials, `validate` and `vocabulary` none.

The CLI CONSTITUTION states the three rules under [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/CONSTITUTION.md#configuration), with the reason for the last: a command that calls no service needs no credentials. Configuration reference gives the file, the types of values and the requirements per command under [Configuration](@/use/configuration.md#configuration).

### Alternatives considered

**Lenient decoding (strings converted to numbers, unknown keys ignored):** a typo would silently fall back to a default in CI.

**An unversioned file:** there would be no way to change the format without breaking existing files.

### Consequences

- A missing or other `apiVersion` or `kind` fails the load, naming the expected value, and so does a top-level key other than `apiVersion`, `kind` and `spec`.
- `concurrency: "2"` under `execution` in the file fails, naming `execution.concurrency` and the expected type ({{ <ref id="REQ-F-013.3" /> }}), while `--set execution.concurrency=2` is the number 2.
- An unknown key fails the load by its path, from the file or from `--set` ({{ <ref id="REQ-F-013.4" /> }}). An environment variable that names no key is never read.
- A plugin's settings are the exception: they follow the plugin's schema ({{ <ref id="ADR-0005" /> }}), and text is parsed there, from every source.
- A repository with no token loads ({{ <ref id="FEAT-03" /> }}). `sauron validate` checks the files ({{ <ref id="REQ-F-011.3" /> }}) and `sauron vocabulary` lists the vocabulary ({{ <ref id="REQ-F-012.3" /> }}); `sauron run` fails at once, naming the three ways to set the token ({{ <ref id="REQ-F-013.5" /> }}).
- An engine's token stays optional; the code gives the reason: the engine's server may not ask for one.
- A configuration that fails to load or to meet its command's requirements is one error line on the standard error, printed before the application's graph exists, with no event log of it.
- No credential check goes into the load or into the check of the configuration's shape.

## A verifiable supply chain {#adr-0022}

The CLI is built with pinned tools and actions into static binaries, each inventoried and scanned, because a tag can move, a dynamic binary breaks on minimal CI images and a known vulnerability would ship unnoticed.

### Context

The CLI is one Go binary. It holds the tokens of the Git host and the engine ({{ <ref id="NFR-SUP-001" /> }}), and it runs where CI runs, on a developer's machine or a runner ({{ <ref id="NFR-PRT-001" /> }}). The CLI's CI workflow lints, tests, builds and scans it, and the integration tests run on a binary it built.

### Decision

The build is pinned, static and scanned:

- **Pinned tools and actions.** golangci-lint and trivy are pinned to the versions in the CLI README's Commands (2.14.0 and 0.76.2), and the targets that use them refuse another version. GitHub Actions are pinned by SHA. Each CI job is one Make target.
- **Static binaries.** Every binary is built with no cgo, for macOS and Linux on amd64 and arm64, cross-compiled on Ubuntu.
- **SBOM and vulnerability gate.** Each binary gets a CycloneDX SBOM made by trivy, and trivy scans it: a known HIGH or CRITICAL vulnerability fails the job.
- **A stamped version.** The build sets the binary's name, version and commit, which `sauron version` prints.

The root CONSTITUTION states the rules under [Tooling and CI](https://github.com/Delfimarime/sauron/blob/main/CONSTITUTION.md#tooling-and-ci), and the CLI README the outcome under [Commands](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#commands) and [CI](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#ci).

### Alternatives considered

**Actions pinned by tag:** a tag can be moved, a SHA cannot.

**Dynamic (cgo) binaries:** they depend on the host's libc and break on minimal CI images.

**No vulnerability gate:** a known HIGH or CRITICAL vulnerability would ship unnoticed.

### Consequences

- There is one static binary for each of macOS and Linux on amd64 and arm64 ({{ <ref id="NFR-PRT-001.1" /> }}); a Linux binary runs on any distribution of its architecture.
- The tests run on Ubuntu and on macOS ({{ <ref id="NFR-PRT-001.2" /> }}), and only code that passed lint and the tests is built.
- Each binary has its SBOM ({{ <ref id="NFR-SUP-001.1" /> }}): the Go modules compiled into it, read from the build information Go embeds. The SBOM is kept whether the scan passes or not.
- A dependency with a known HIGH or CRITICAL vulnerability fails the build ({{ <ref id="NFR-SUP-001.2" /> }}).
- A failure reproduces locally with `make cli/<target>`: `make cli/dist`, `make cli/sbom` and `make cli/scan` build, describe and scan the binary of one platform.
- `sauron version` prints `<name> <version> (<commit>)` ({{ <ref id="NFR-SUP-001.3" /> }}). The version is the `package.json` version and a suffix CI passes (`RELEASE`, `PRE-RELEASE.<n>` or `SNAPSHOT.<n>`); a local build is a `SNAPSHOT`, and a build without ldflags is `dev` (`none`).
- A run's `overview.yaml` holds the CLI's version and commit, so a report names the build that wrote it.
- The integration tests run on the `linux_amd64` binary that was built and scanned.
- The macOS binaries are not signed.

## Gherkin as the scenario language {#adr-0026}

A scenario is a Gherkin feature file, because Given/When/Then reads as plain language, is widely known and supported by editors, and Go has a mature runner.

### Context

The {{ <ref id="ctx.scenarioauthor" /> }} writes the feature files: the scenarios Sauron runs, in its closed vocabulary ({{ <ref id="ADR-0001" /> }}).

A feature file is a Gherkin file (`*.feature`), and a scenario is one test in it. A feature file is a unit of its own, with its own verdict. A book is a directory of tests: the feature files directly inside it. `run` and `validate` take one path, a feature file or a book (see [Units of test](@/use/writing-scenarios.md#units-of-test)).

### Decision

A scenario is a Gherkin feature file. Given/When/Then reads as plain language, it is widely known, editors support it, and Go has a mature runner.

{% <devlab.details summary="For engineers: the parser and the runner"> %}
- The CLI parses a `.feature` file, recording each scenario's group and each step's keyword as written, `And` and `But` included, and runs a suite on the scenario runner.
- The scenario runner may be imported only by the service contracts (the initializer port and its mock), `service/execution`, the integration root (step registration), `integration/runtime` and `integration/plugin`. A lint rule enforces it in `cli`.
- The scenario runner receives only what it converts itself (strings and the block); typed values come from the binder.

The CLI README states the parser and the runner under [Service layer](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#service-layer-internalservice), and the CLI CONSTITUTION which packages may import the scenario runner under [Layering and dependencies](https://github.com/Delfimarime/sauron/blob/main/cli/CONSTITUTION.md#layering-and-dependencies) and what it receives under [Language and binding](https://github.com/Delfimarime/sauron/blob/main/cli/CONSTITUTION.md#language-and-binding).
{% </devlab.details> %}

### Alternatives considered

**A YAML or JSON format of our own:** unreadable for people who do not code, and no editor support, syntax highlighting or common knowledge to build on.

**Tests written in a programming language** (for example Go tests): they shut out non-developers and tie each scenario to code.

### Consequences

- A group is a tag: a scenario tagged `@sauron_group_<name>`, on its Feature, a Rule, the Scenario or Outline, or an Examples table, belongs to the group `<name>` (see [Units of test](@/use/writing-scenarios.md#units-of-test)).
- A step's keyword is kept as written, `And` and `But` included: the report and the printed failures show each step with its keyword as written (see [Report directory](@/use/report-and-telemetry.md#report-directory)).
- A sentence's `keyword` in the vocabulary is the usual Gherkin keyword; plugins' sentences are always `Then` (see [The vocabulary document](@/use/language-reference.md#the-vocabulary-document)).
- The scenario runner stays out of every contract: `step.Table` and `step.DocString` are the only block models a bound function takes. It is never linked into a plugin binary; a lint rule enforces it in `cli` and `plugin-sdk`.
- The vocabulary ({{ <ref id="ADR-0001" /> }}) and the suites ({{ <ref id="ADR-0009" /> }}) build on it.
