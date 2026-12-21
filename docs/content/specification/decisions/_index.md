+++
title = "Decisions"
description = "The system decisions: the ones that shape Sauron as a whole, its product contracts, the boundaries between its containers and the rules every part follows."
weight = 30
sort_by = "weight"
template = "docs.html"

[extra]
kind = "adr"
audience = ["operator", "developer", "plugin-author", "security"]

[[extra.records]]
id = "ADR-0001"
status = "accepted"
date = "2026-11-18"
requirements = ["REQ-F-001", "REQ-F-008"]
elements = ["ctx.scenarioauthor", "cmp.run.discovery", "cmp.run.execution"]

[[extra.records]]
id = "ADR-0002"
status = "accepted"
date = "2026-11-22"
requirements = ["REQ-F-003", "REQ-F-004", "REQ-F-010"]
elements = ["cmp.run.config", "cmp.int.providers", "cmp.run.execution"]

[[extra.records]]
id = "ADR-0003"
status = "accepted"
date = "2026-11-22"
requirements = ["REQ-F-011", "REQ-F-012", "REQ-F-013"]
elements = ["cmp.run.config", "cmp.run.cmd"]

[[extra.records]]
id = "ADR-0004"
status = "accepted"
date = "2026-11-18"
requirements = ["REQ-F-001"]
elements = ["ctx.scenarioauthor", "cmp.int.vocabulary", "cmp.int.catalog", "cmp.int.runtime"]

[[extra.records]]
id = "ADR-0005"
status = "accepted"
date = "2026-11-22"
requirements = ["REQ-F-007", "NFR-MNT-001"]
elements = ["ctr.plugin", "cmp.host.launcher", "cmp.host.client", "cmp.host.registry", "cmp.sdk.protocol", "cmp.sdk.api"]

[[extra.records]]
id = "ADR-0006"
status = "accepted"
date = "2026-11-22"
elements = ["ctr.cli", "ctr.plugin", "cmp.sdk.protocol"]

[[extra.records]]
id = "ADR-0007"
status = "accepted"
date = "2026-11-26"
requirements = ["REQ-F-007"]
elements = ["cmp.host.registry", "cmp.host.client", "cmp.sdk.protocol", "cmp.sdk.extension"]

[[extra.records]]
id = "ADR-0008"
status = "accepted"
date = "2026-11-22"
requirements = ["NFR-SEC-003", "NFR-OBS-001", "REQ-F-016"]
elements = ["cmp.host.launcher", "cmp.host.relay", "cmp.host.logger", "ctr.plugin"]

[[extra.records]]
id = "ADR-0009"
status = "accepted"
date = "2026-11-22"
requirements = ["REQ-F-012"]
elements = ["ctr.webapp", "cmp.run.cmd", "cmp.run.usecase"]

[[extra.records]]
id = "ADR-0010"
status = "accepted"
date = "2026-12-02"
requirements = ["REQ-F-008", "REQ-F-014"]
elements = ["ctr.report", "cmp.run.cmd", "cmp.run.execution"]

[[extra.records]]
id = "ADR-0011"
status = "accepted"
date = "2026-12-02"
requirements = ["REQ-F-017"]
elements = ["ctr.webapp", "cmp.run.config", "cmp.run.usecase"]

[[extra.records]]
id = "ADR-0012"
status = "accepted"
date = "2026-12-02"
requirements = ["REQ-F-017", "REQ-F-018"]
elements = ["ctr.webapp", "ctx.gitserver", "cmp.run.cmd", "cmp.run.usecase"]

[[extra.records]]
id = "ADR-0013"
status = "accepted"
date = "2026-12-02"
requirements = ["REQ-F-018", "REQ-F-019"]
elements = ["ctr.webapp", "ctr.report", "cmp.run.service"]

[[extra.records]]
id = "ADR-0014"
status = "accepted"
date = "2026-12-02"
requirements = ["REQ-F-007", "REQ-F-011"]
elements = ["cmp.run.config", "cmp.int.runtime", "cmp.host.registry", "cmp.sdk.expression"]

[[extra.records]]
id = "ADR-0015"
status = "accepted"
date = "2026-11-30"
elements = ["ctr.cli", "ctr.webapp"]

[[extra.records]]
id = "ADR-0016"
status = "accepted"
date = "2026-11-18"
requirements = ["NFR-PRT-001", "NFR-SUP-001"]
elements = ["ctr.cli", "ctr.webapp", "cmp.run.main", "cmp.run.cmd"]

[[extra.records]]
id = "ADR-0031"
status = "accepted"
date = "2026-12-02"
requirements = ["REQ-F-020"]
elements = ["ctr.webapp", "cmp.run.usecase"]

[[extra.records]]
id = "ADR-0032"
status = "accepted"
date = "2026-12-03"
requirements = ["REQ-F-021", "NFR-SEC-006"]
elements = ["ctx.agent", "ctr.cli", "ctr.webapp"]

[[extra.records]]
id = "ADR-0033"
status = "accepted"
date = "2026-12-08"
requirements = ["REQ-F-017"]
elements = ["ctr.webapp", "ctr.report", "cmp.run.config", "cmp.run.discovery", "cmp.run.usecase"]

[[extra.records]]
id = "ADR-0034"
status = "accepted"
date = "2026-12-21"
requirements = ["REQ-F-022"]
elements = ["ctx.scenarioauthor", "ctx.agent", "ctr.webapp", "cmp.run.config", "cmp.run.usecase"]

[[extra.records]]
id = "ADR-0035"
status = "accepted"
date = "2026-12-08"
requirements = ["REQ-F-023", "REQ-F-010"]
elements = ["ctx.scenarioauthor", "cmp.int.providers"]

[[extra.records]]
id = "ADR-0039"
status = "accepted"
date = "2026-12-21"
requirements = ["REQ-F-008", "REQ-F-017", "REQ-F-018", "REQ-F-019", "NFR-SEC-006"]
elements = ["ctx.operator", "ctr.cli", "ctr.webapp", "cmp.run.cmd"]
+++

This page holds the system decisions. Each section below is one decision record: its status and date, its context, the decision, the alternatives considered and its consequences. The decisions that shape how the Sauron CLI works inside are on [the Sauron CLI decisions](@/specification/decisions/sauron-cli.md).

## Gherkin as the scenario language {#adr-0001}

A scenario is a Gherkin feature file, because Given/When/Then reads as plain language, is widely known and supported by editors, and Go has a mature runner.

### Context

The {{ <ref id="ctx.scenarioauthor" /> }} writes the feature files: the scenarios Sauron runs.

A feature file is a Gherkin file (`*.feature`), and a scenario is one test in it. A feature file is a unit of its own, with its own verdict. A project is a directory of tests: the feature files directly inside it. `run` and `validate` take one path, a feature file or a project (see [Units of test](@/concepts/units-of-test.md)).

### Decision

A scenario is a Gherkin feature file. Given/When/Then reads as plain language, it is widely known, editors support it, and Go has a mature runner.

{% <devlab.details summary="For engineers: the parser and the runner"> %}
- The CLI parses a `.feature` file, recording each scenario's group and each step's keyword as written, `And` and `But` included, and runs a suite on the scenario runner.
- Only these parts of the CLI may depend on the scenario runner: the service layer's scenario initializer contract and its mock, the runner, the integration's step registration, its parameter types and its plugin host. A lint rule enforces it in the CLI.
- The scenario runner receives only what it converts itself (strings and the block); typed values come from the binder.
{% </devlab.details> %}

### Alternatives considered

**A YAML or JSON format of our own:** unreadable for people who do not code, and no editor support, syntax highlighting or common knowledge to build on.

**Tests written in a programming language** (for example Go tests): they shut out non-developers and tie each scenario to code.

### Consequences

- A group is a tag: a scenario tagged `@sauron_group_<name>`, on its Feature, a Rule, the Scenario or Outline, or an Examples table, belongs to the group `<name>` (see [Units of test](@/concepts/units-of-test.md)).
- A step's keyword is kept as written, `And` and `But` included: the report and the printed failures show each step with its keyword as written (see [Report directory](@/reference/report-directory.md)).
- A sentence's `keyword` in the vocabulary is the usual Gherkin keyword; plugins' sentences are always `Then` (see [The vocabulary document](@/reference/vocabulary-document.md)).
- The scenario runner stays out of every contract: the SDK's `Table` and `DocString` are the only block models a bound step receives. It is never linked into a plugin binary; a lint rule enforces it in the CLI and the SDK.

## Environment-neutral scenarios: the configuration chooses where and how {#adr-0002}

The configuration, never the scenario, sets the repository, the engine, the timeouts and the cleanup, so one scenario runs on another engine or repository and the timings stay with the operator.

### Context

A scenario changes one repository, on GitLab or GitHub, and asserts on one engine: the repository's own CI or Argo Workflows. The providers do not support the same sentences: GitHub has no job artifacts, GitLab no workflow artifacts, and Argo no `CANCELED` and no artifact downloads.

Many steps wait: for a workflow to be triggered, for a status, for a job to finish. A contract method sets no timeout of its own; Sauron hands it the scenario's context as it is, and a waiting method keeps checking until that context is done.

What a scenario leaves behind is real: branches, merge requests, pipelines, workflow runs and Argo workflows on the Git host and the engine, and the project's CI variables when it sets them.

A value that changes between runs is a parameter, and scenarios meant for different stages need different values within one run.

### Decision

The configuration says where and how a scenario runs; the scenario says only what it does and what it asserts. The configuration names the one repository and the engines, and which engine runs: the one `--engine` names, else the one marked `default: true`, else the repository's own CI. It sets `execution.scenario_timeout` (30 minutes by default), how often a waiting step probes (`execution.poll`), how long a package or image step waits for its registry (`registries.<x>.pull_wait`) and whether the merge requests a scenario opened are closed after it (`execution.post_execution_cleanup.enabled`).

There is no `within`. How long a workflow or a job may take is the scenario's to assert, with `should take at most`.

A scenario names no environment. It may name, by a tag, a preset of parameter values: a file of the project that sets parameter values and nothing else, never the repository, an engine, a timeout or the cleanup.

What a scenario changes is its own to undo. It may set plain variables on its project's CI for its run, and the cleanup restores them as it removes the branches and stops the runs the scenario made.

Configuration reference states the outcome under [Configuration](@/reference/configuration.md#configuration), Language under [The language](@/reference/language.md#the-language) (Engines and timing) and [Variables](@/reference/language.md#variables), and Units of test under [Presets](@/concepts/units-of-test.md#presets).

### Alternatives considered

**Scenarios name the repository, the engine and their own timeouts** (a `within` clause): the same scenario could not run against another engine or repository, and timings depend on the environment, so they belong to the operator.

### Consequences

- The same feature file runs on another engine with no edit, by `--engine` or the default ({{ <ref id="REQ-F-004.1" /> }}). A Git-only sentence fails on an engine that is not the repository's own CI, and `sauron validate` reports it beforehand.
- No contract method sets a deadline of its own. A waiting sentence of the repository or the engine waits up to the scenario's timeout, probing at the configured interval, and `no workflow should be triggered` waits out the rest of it before it passes.
- A scenario that runs out of time ends as timed out, and its cleanup still runs ({{ <ref id="REQ-F-010.5" /> }}).
- The cleanup always happens, whatever the outcome: new branches are deleted and unfinished runs are cancelled or stopped. Merge requests are closed only while `post_execution_cleanup.enabled` is true, its default, and one a scenario names with `the merge request {int} is open` never is. A project variable the scenario created is deleted, and one it overwrote gets its old value back, whatever that setting says. A commit on an existing branch is never undone.
- Two other limits are set in the configuration. A download's stall timeouts (`http.download.connect_timeout`, `read_timeout`) each bound one attempt, never the step. `registries.<x>.pull_wait` (1m by default for each registry; 0 checks once) bounds how long `should exist` and `is downloaded as` wait while the registry answers "not found" or fails in a way another attempt may not meet. The scenario's timeout still wins over both.
- A scenario holds no address, credential, timeout or cleanup setting. A value that changes from one `sauron run` to the next is a parameter, given with `--parameter` or `SAURON_PARAMETER_<NAME>`, which the configuration file cannot hold; a value that differs between the scenarios of one run comes from the preset each one names.

## A versioned, strict configuration {#adr-0003}

The configuration file declares its version and is decoded strictly, so a typo fails instead of falling back to a default and the format can change without breaking files.

### Context

The operator writes the configuration file. `sauron`, `run`, `validate` and the vocabulary commands each load the configuration once, before anything else starts, from that file (`--config`, else `configuration.yaml` or `configuration.json` in Sauron's home), the `SAURON_` environment variables and `--set`; `version` loads none.

Environment variables and `--set` values are text by nature, while the file is YAML, whose values have types of their own.

Only a run, started by `run` or by the web app, calls a Git host or an engine. `validate` checks feature files and the vocabulary commands list sentences; none calls a service. The credentials are the repository's token and the secrets of the `http.servers` entries; an engine's token is optional.

### Decision

- **The file is versioned.** It opens with `apiVersion: sauron.raitonbl.github.io/v1` and `kind: Configuration`, and every setting goes under `spec`.
- **File values are decoded strictly; only text is parsed.** A value in the file must have the YAML type its key declares, and nothing is converted. Environment and `--set` text is parsed to the key's type.
- **Loading checks the structure only.** What a command needs beyond it is a requirement the command declares when it loads the configuration: `sauron` and `run` declare the credentials, `validate` and the vocabulary commands none.

The reason for the last rule: a command that calls no service needs no credentials. Configuration reference gives the file, the types of values and the requirements per command under [Configuration](@/reference/configuration.md#configuration).

### Alternatives considered

**Lenient decoding (strings converted to numbers, unknown keys ignored):** a typo would silently fall back to a default in CI.

**An unversioned file:** there would be no way to change the format without breaking existing files.

### Consequences

- A missing or other `apiVersion` or `kind` fails the load, naming the expected value, and so does a top-level key other than `apiVersion`, `kind` and `spec`.
- `scenario_timeout: 3` under `execution` in the file fails, naming `execution.scenario_timeout` and the expected type ({{ <ref id="REQ-F-013.3" /> }}), while `--set execution.scenario_timeout=45m` is text parsed to the key's type.
- An unknown key fails the load by its path, from the file or from `--set` ({{ <ref id="REQ-F-013.4" /> }}). An environment variable that names no key is never read.
- A plugin's settings are the exception: they follow the plugin's schema ([Configuration](@/reference/configuration.md#plugins)), and text is parsed there, from every source.
- A repository with no token loads ({{ <ref id="FEAT-03" /> }}). `sauron validate` checks the files ({{ <ref id="REQ-F-011.3" /> }}) and `sauron show vocabulary` lists the vocabulary ({{ <ref id="REQ-F-012.3" /> }}); `sauron run` fails at once, naming the three ways to set the token ({{ <ref id="REQ-F-013.5" /> }}).
- An engine's token stays optional; the code gives the reason: the engine's server may not ask for one.
- A configuration that fails to load or to meet its command's requirements is one error line on the standard error, printed before the application's graph exists, with no event log of it.
- No credential check goes into the load or into the check of the configuration's shape.

## A built-in vocabulary, extended only by plugins {#adr-0004}

Scenarios use only the sentences Sauron or a declared plugin declares, and their authors write no step definitions, so every scenario speaks one language and can move between engines.

### Context

Sauron tests CI workflows on GitHub, GitLab and Argo Workflows with scenarios written in Gherkin ({{ <ref id="ADR-0001" /> }}). The {{ <ref id="ctx.scenarioauthor" /> }} writes the feature files; the operator writes the configuration that names the repository and the engine they run against.

Gherkin gives a step no meaning of its own. Something must turn each step's text into a typed call, to a Git host, an engine, a built-in tool or a plugin's operation, and check the values the step writes. In Sauron that is the binder: it captures each value, fills its dynamic values, converts it to its type and calls what the sentence is bound to.

A sentence is declared as an expression: words and typed placeholders, such as `job "{string}" should take at most {duration}`. The sentence decides whether a value is quoted, and its placeholder's type decides which values it takes.

### Decision

The vocabulary is closed. A step is one of the sentences Sauron declares in its core table or one that a declared {{ <term id="plugin" text="plugin" /> }} declares, and nothing else: a scenario's author adds no sentence and writes no step definition. Each sentence is declared once, and only Sauron binds it. Every core sentence carries a keyword, a description and an example; a plugin's sentence may come without a description or an example, and then shows empty in `sauron show vocabulary`, and Sauron gives it the keyword `Then`.

A sentence is declared, never written as a regular expression. [Glossary](@/reference/glossary.md) states the outcome, and Language under [The language](@/reference/language.md#the-language).

### Alternatives considered

**Authors write their own step definitions** (Go code): each team would grow its own dialect, so scenarios would no longer be one language and could not move between engines. Step code would also need maintaining and reviewing.

### Consequences

- `sauron show vocabulary` and the web app list every sentence a scenario can use with the configured repository, engine and plugins, Sauron's own each with its example ({{ <ref id="FEAT-04" /> }}) ({{ <ref id="REQ-F-012.1" /> }}).
- A step that no sentence matches errors its scenario as not implemented: the scenario errors with the reason `undefined` and the command fails ({{ <ref id="REQ-F-001.1" /> }}). `sauron validate` reports it beforehand as `UNDEFINED-STEP`.
- A value is checked against its placeholder's type before the step acts, and a value that is not valid fails the step, naming its placeholder ({{ <ref id="REQ-F-001.2" /> }}).
- The {{ <ref id="cmp.int.catalog" /> }} is the one list of sentences that `run`, `validate` and the vocabulary commands read: the core table first, then each plugin's sentences. A text declared twice, by the core and a plugin, is rejected, naming both sources.
- A scenario never names its engine or its repository: the same step is bound to whatever the configuration selects ({{ <ref id="ADR-0002" /> }}).
- Sauron's own sentences use built-in placeholders only; a type the configuration defines serves a plugin's sentences.
- Each core sentence's example must parse as that sentence, bind and convert, and match no other sentence, a plugin's included. The CLI's tests enforce it.

## A gRPC-based plugin system {#adr-0005}

Plugins are separate programs that Sauron starts and calls over gRPC to add sentences, so a plugin crash cannot take Sauron down and the contract is typed, versioned and language-neutral.

### Context

The closed vocabulary ({{ <ref id="ADR-0004" /> }}) holds Sauron's own sentences: those of the repository, the engines and the built-in tools. A check of any other system needs sentences that Sauron does not have, written by a {{ <ref id="ctx.pluginauthor" /> }}.

### Decision

An extension runs out of process. A plugin declares sentences and serves one operation for each: it adds sentences to the vocabulary and is not a provider. A plugin is a separate binary built with `plugin-sdk`, which Sauron starts as a child process and talks to over gRPC; it is configured the way Terraform configures a provider.

{% <devlab.details summary="For engineers: where the shared code lives"> %}
Sauron is three Go modules. `cli` builds the `sauron` binary and depends on `plugin-sdk`, never the reverse. `plugin-sdk` holds what a plugin author calls and what host and plugin must both agree on: the wire, the handshake, trace propagation and which Go type each parameter type delivers.

The protocol, the generated gRPC code and the codec live in `plugin-sdk`; Sauron's client stays in the CLI.
{% </devlab.details> %}

[Glossary](@/reference/glossary.md) states the outcome, and The plugin contract under [Protocol](@/reference/plugin-contract.md#protocol).

### Alternatives considered

**Go's `plugin` package:** a crash takes Sauron down, and the toolchain and dependency versions must match exactly.

**One script run per step:** there would be no typed contract and no state between calls.

gRPC to a child process gives a language-neutral contract, process isolation and a versioned handshake.

### Consequences

- Every plugin is declared by name in the configuration, with its `file` ({{ <ref id="FEAT-05" /> }}). A file that does not exist or is not executable fails every command that launches the plugins, naming the plugin; every launch failure is reported, in name order.
- A plugin's sentences appear in the vocabulary with the keyword `Then` and the plugin's name as their source ({{ <ref id="REQ-F-007.1" /> }}): a plugin checks, it does not act.
- A matching step calls the operation by its full gRPC path, with each value converted to its type, the scenario's values and files, and its Git ref and workflow run when recorded ({{ <ref id="REQ-F-007.2" /> }}). A plugin changes the scenario's values and files only through the changes its response carries, applied before the step ends ({{ <ref id="REQ-F-007.3" /> }}). Files travel by path, never by content.
- A plugin process gets none of Sauron's environment and none of its HTTP transport: it has its own network and whatever its settings give it.
- The wire is the protobuf contract of the SDK, which The plugin contract links under [Protocol](@/reference/plugin-contract.md#protocol). A plugin of another protocol version is refused at the handshake, and Sauron refuses the same settings schema from a plugin written in another language as the SDK would.
- The generated gRPC code is committed; the SDK's CI generates it again and fails on any difference ({{ <ref id="NFR-MNT-001.1" /> }}).
- The plugin host never depends on the providers' contracts, the providers or the built-in tools. The CLI's lint rules enforce it: extensions are not providers.

## A separate plugin SDK, versioned on its own {#adr-0006}

The plugin SDK is a module of its own, with its own version, apart from the CLI and the black-box tests, so plugin authors never import the whole CLI and its dependencies.

### Context

Sauron is a binary, `sauron`, and an extension point. A plugin is a separate binary that adds sentences: Sauron starts it and calls it over gRPC ({{ <ref id="ctr.plugin" /> }}). Some code is needed on both sides of that call: the handshake, the generated gRPC code, the codec, trace propagation, which Go type each parameter type delivers and how a table is read. A plugin author also needs what an operation receives and returns.

Sauron is also tested from the outside: a test runs the built binary and checks its output, its exit status and its report, as a user would.

### Decision

Sauron's source tree holds three independent Go modules: the CLI module, the `sauron` binary; the SDK, what a plugin author imports and what Sauron and a plugin agree on ({{ <ref id="cmp.sdk.protocol" /> }}); and the black-box test module. The CLI depends on the SDK, never the reverse, and the black-box tests import neither.

### Alternatives considered

**One module:** plugin authors would import the whole CLI and its dependencies. The SDK needs its own version and compatibility promise, and the black-box tests must not import the code they test.

### Consequences

- Code goes where the first matching rule puts it: what a plugin author calls or receives is public in the SDK; what host and plugin must both agree on is in the SDK, private to it unless the CLI must call it; everything else is private to the CLI, turning step text into values and all provider machinery included.
- The client stays with the host: the SDK ships the shared wire and the plugin's server, and Sauron's client and factory live in the CLI.
- Nothing outside Sauron imports the CLI: a general library with no Sauron concept that others may use goes in the SDK.
- The CLI builds against the sibling SDK in the same tree, not a released one, so installing the CLI at a version with the Go toolchain does not work; the repository's build is the build.
- The SDK has its own version and its own release, the Git tag `plugin-sdk/vX.Y.Z`, and a plugin requires the module at that version.
- The black-box tests run the binary the CLI's build produces, unless told to run another, so they test what a user runs.
- CI calls one workflow per module. A change to the SDK runs all three; a change to the CLI or the black-box tests runs the CLI's workflow, then the black-box tests on the binary it built.
- No binary links a test dependency: the test library stays in tests and mocks, and the scenario runner is never linked into a plugin binary. Lint rules enforce both in the CLI and the SDK.

## Plugins declare their sentences and settings before they are configured {#adr-0007}

A plugin declares its sentences and the schema of its settings before it gets any, and Sauron checks the settings, so they are checked without configuring the plugin and errors come early and alike.

### Context

`run`, `validate`, the vocabulary commands, `sauron` when the web app starts and every execution of the web app launch every declared plugin ({{ <ref id="FEAT-05" /> }}). Each needs the plugins' sentences. Only a run executes scenarios, whether `run` starts it or an execution of the web app does; `validate` and the vocabulary commands call no Git host or engine and need no credentials ({{ <ref id="ADR-0003" /> }}).

A plugin's settings come from the configuration and from `SAURON_PLUGIN_<NAME>_<PATH>` variables. A sensitive setting comes only from its variable, and its value is added to the command's mask.

### Decision

After the handshake Sauron reads a plugin's sentences and the schema of its settings, sending none. The commands that run scenarios, `validate` and the web app's start check the settings against that schema; only a run configures the plugin.

The calls follow one order, as Terraform reads a provider's schema before it configures it:

1. After the handshake, Sauron calls `Capabilities`, which returns the sentences and the schema with no settings sent. Every command that launches the plugins does this.
2. Once every plugin has launched, `run`, `validate`, the web app's start and every execution of the web app check each plugin's settings against its schema, with no call to the plugin. The vocabulary commands check none.
3. Only a run calls `Configure`, once per plugin and before any scenario, with the checked settings and the trace broker ID.

{% <devlab.details summary="For engineers: the calls of the protocol"> %}
A plugin's `Factory` declares its sentences (`Capabilities`) and the schema of its settings (`Schema`), both static, and builds the extension from the settings (`New`). The sentences are asked before `Configure`, and the schema is part of the `Capabilities` response.
{% </devlab.details> %}

The plugin contract states the order under [Protocol](@/reference/plugin-contract.md#protocol), and Configuration reference what each command does under [Configuration](@/reference/configuration.md#configuration) (`plugins`). [Build a plugin](@/tutorials/build-a-plugin.md) gives the reason for the first step: the sentences are static, the same whatever the settings, so Sauron reads them before it sends any.

### Alternatives considered

**Each plugin validates its own settings inside `Configure`:** `validate` could not check settings without configuring the plugin, and errors would come late and differ from plugin to plugin.

The vocabulary commands check no settings so that they work without them.

### Consequences

- A plugin's sentences never depend on its settings. `New` receives the settings only when Sauron runs scenarios.
- A wrong setting fails the start before any feature file is read, and every failure is reported, naming paths, types and variables but never a value. A key the schema does not declare fails `sauron validate` with `plugin "vault": settings: auth.tokn: unknown attribute` ({{ <ref id="REQ-F-007.4" /> }}).
- `validate` checks the settings without credentials: a required sensitive setting may be absent there, and every other check is `run`'s. It launches every declared plugin to read its sentences and the schema of its settings, so the plugin binaries must be there. It never calls `Configure`, so no plugin builds its extension.
- The vocabulary commands read no `SAURON_PLUGIN_*` variable, add nothing to the mask and send no settings, so a setting a plugin would refuse, or a stale variable, does not stop them.
- A plugin that refuses its settings in `Configure` fails `run` at once, naming the plugin, before any scenario runs ({{ <ref id="REQ-F-007.6" /> }}).
- A plugin's operations answer `FailedPrecondition` until `Configure` has succeeded, and a plugin sends no spans before it: its launch is not traced by the plugin.
- A schema that breaks the SDK's rules fails the launch in every command, the vocabulary commands included, naming the plugin.

## Plugins are isolated from Sauron's secrets {#adr-0008}

A plugin starts with none of Sauron's environment, so it never receives Sauron's tokens, and its telemetry comes back through Sauron, so its spans are masked and filed in the scenario's folder.

### Context

A plugin is a separate binary built with the SDK; Sauron starts it and talks to it over gRPC ({{ <ref id="FEAT-05" /> }}). Sauron's environment can hold its tokens, such as `SAURON_REPOSITORY_TOKEN`, and OpenTelemetry's `OTEL_*` variables.

Sauron writes its log lines as ECS JSON, masked, and in `run` files every span and log line by its trace id, in the folder of the scenario whose trace it carries ([Telemetry](@/reference/telemetry.md)). A plugin's operations run inside a scenario's step.

### Decision

The launcher starts a plugin binary with none of Sauron's environment, `OTEL_*` included. A value reaches the plugin only as a setting, sent with `Configure`.

A plugin's telemetry comes back through Sauron.

{% <devlab.details summary="For engineers: how spans and log lines come back"> %}
In `Configure`, Sauron serves the OTLP trace service on a broker ID and sends that ID; the plugin continues the trace from each call's `traceparent` and sends its spans there, and Sauron ends each on its own span processors, as if it had ended in Sauron. The lines the plugin host parses from the plugin's stderr are written as entries of Sauron's logger.
{% </devlab.details> %}

[Telemetry](@/reference/telemetry.md) states the outcome, and The plugin contract the plugin's half under [Protocol](@/reference/plugin-contract.md#protocol).

### Alternatives considered

**Plugins inherit Sauron's environment:** they would receive its tokens.

**Plugins export their own spans:** each would need an exporter and its configuration, and its spans would be neither masked nor filed in the scenario's folder.

### Consequences

- A plugin cannot read Sauron's tokens from its environment ({{ <ref id="NFR-SEC-003.1" /> }}). What it needs comes as settings: from the configuration, or from a `SAURON_PLUGIN_<NAME>_<PATH>` variable that Sauron reads and resolves against the plugin's schema.
- A span a plugin records during a step is in that scenario's `traces.jsonl`, in the scenario's trace ({{ <ref id="REQ-F-016.4" /> }}), and on the error output with Sauron's own when `OTEL_TRACES_EXPORTER` is `console`.
- A plugin sends no span before `Configure`, so its launch is not traced by it. Its exporter sends each span as it ends, with no retries.
- A line an operation logs with the SDK's logger carries the call's trace id and lands in that scenario's `logs.jsonl` ({{ <ref id="NFR-OBS-001.2" /> }}), at `log.level` and masked; a line with no trace id goes to the run's. Plugins get no level setting.
- The logger names a plugin's lines `plugin.<name>.<binary>` and the plugin host's own `plugin.<name>`. A line that is not a JSON log line is logged whole, as its message.
- Once the plugin serves, Sauron discards anything else the plugin writes to its error output: only the SDK's logger still reaches Sauron.
- The lines of a plugin's start-up come before the run, so they reach only the error output.

## Versioned documents from the binary: the vocabulary, the commands and the configuration keys {#adr-0009}

The vocabulary, the commands and the configuration keys are versioned documents with schemas that the binary exports; the web app shows the vocabulary, and the site generates its references from all three.

### Context

What a scenario can say depends on the configuration. The Git-only sentences are left out when the engine is not the repository's own CI, every declared plugin adds its sentences, and the configuration defines custom placeholder types. `sauron show vocabulary` and `sauron export vocabulary` show the result: the sentences, every placeholder type and the dynamic values ({{ <ref id="FEAT-04" /> }}). The web app shows it on its vocabulary pages.

The commands with their flags, and the configuration's keys with their types, defaults and environment variables, are defined in the binary as well.

The documentation site generates its language, commands and configuration references from these documents.

### Decision

The vocabulary, the commands and the configuration keys are each one document. The `Vocabulary`, `Commands` and `ConfigurationKeys` documents, in JSON or YAML, each declare an `apiVersion` and a `kind`, and each `apiVersion` of a kind has its JSON Schema in a directory of its own. `sauron show vocabulary` prints the vocabulary and `sauron export vocabulary` writes it; `sauron export commands` writes every command with its synopsis, its help and its flags, and `sauron export configuration` writes every key with its type, its default and its environment variable. The web app draws the vocabulary on its vocabulary pages, which load nothing from another host.

Commands reference states the outcome under [The vocabulary](@/reference/commands.md#the-vocabulary), [sauron export commands](@/reference/commands.md#sauron-export-commands) and [sauron export configuration](@/reference/commands.md#sauron-export-configuration); [The web app](@/concepts/web-app.md) shows the vocabulary pages, [The vocabulary document](@/reference/vocabulary-document.md) the vocabulary's format, and [Configuration](@/reference/configuration.md#configuration) the generated keys.

### Alternatives considered

**Documentation pages only, for the vocabulary:** editors and other tools need a machine-readable form with a schema.

**The commands and the configuration keys written by hand on their pages:** each would be a second copy of what the binary defines.

### Consequences

- A new format gets a new `apiVersion` and directory. The tests validate each command's output against its schema, which allows no extra keys, and a golden sample guards it; a change to a format changes both.
- Each document's order is fixed. The vocabulary's: types by name, dynamic values by path, sentences by keyword, then text, then source; every key is always written, except a sentence's `block` and a plugin table's `columns`. The commands come in the order the help lists them, each before its sub-commands, and the keys by path.
- The dynamic values are generated from the template data a scenario has, not written by hand.
- Each document names the CLI's version and commit, and the vocabulary also the repository's kind and the engine. The documentation site commits none of what it generates, because the documents carry the commit hash.
- The vocabulary commands call no Git host or engine and need no credentials. They launch the plugins only to read their sentences, so they check no setting.
- `export commands` and `export configuration` read no configuration, so their documents hold no credential: a secret key is marked secret and never has a default. A default that depends on the machine is written as its rule (`linux/<host arch>`), so the generated pages are the same on every machine.

## Every run writes a versioned report directory {#adr-0010}

Every run writes a report directory of versioned files for programs to read, since the printed lines are for people and may change.

### Context

`sauron run` ({{ <ref id="FEAT-01" /> }}) says how it goes on the error output, one plain line at a time, and, at the end, prints the totals on the output. Those lines are for people and may change.

Scenarios in no group run in parallel, each with its own trace, and a signal can drain or cancel a run, or kill the process, before the run ends. The web app shows a run's logs and traces while it goes, from the scenario files the run writes.

### Decision

**The report directory is what a program reads, and every run writes one:** to the `<report-dir>` given to `run`, or, without one, to a folder `run` makes and names. Its overviews declare an `apiVersion` and a `kind`. What a command prints is for people; scripts read the run's `overview.yaml`.

**It is written live.** The files are rewritten as the run goes, so a run that stops leaves what it reached. The run's `status` is `running` until the run ends, then `finished`.

**It is the only report.** No other artifact is generated from it, on request or otherwise.

[Report directory](@/reference/report-directory.md), the Commands reference under [`sauron run`](@/reference/commands.md#sauron-run) and [Web app](@/concepts/web-app.md) state the outcome.

### Alternatives considered

**Scripts parse the printed output:** the lines are written for people and may change, whereas versioned files (`apiVersion` and `kind`) can evolve without breaking scripts.

**A rendered HTML report generated on first request:** a second artifact, a renderer and a generating state for what the files already hold.

**Deferring only the overviews:** the live log and trace pages read the scenario files during the run, so only two files could wait, splitting one artifact in two.

### Consequences

- A script reads one file. The run's `overview.yaml` holds the status, the verdict and every scenario with its outcome.
- What `run` prints is for people and never has colour ({{ <ref id="REQ-F-008.6" /> }}): one line per finished scenario on the error output, then the totals and `Report: <report-dir>`.
- Each scenario's evidence is in a folder of its own: its overview, its steps as written, its logs and its traces.
- Every run needs a folder it can write to. `run` refuses an empty `<report-dir>` and a folder that is not empty.
- The report can fail a run. A file that cannot be written makes the verdict `failed`, and changes no scenario's outcome.
- Nothing waits on a renderer: a run's report is complete the moment the run ends.

## Every project lives in Sauron's home, one folder per project {#adr-0011}

Every project and every execution lives under one folder, Sauron's home, so Sauron lists its projects by itself, an execution outlives a restart, and moving the home moves everything.

### Context

The web app runs projects and keeps their executions. A project is a folder of feature files, local or cloned from a Git repository, and needs a place on disk; an execution keeps its report directory ({{ <ref id="ADR-0010" /> }}), which must outlive a restart. A project has a name, a description, tags, typed parameters and shared values, and its folder may hold feature files the user did not select, some of them broken.

### Decision

- **Every project lives in Sauron's home.** Every project, local or Git, is a folder directly inside the `projects` folder of the home. The home is set only by `SAURON_HOME`, and is `~/.sauron` when it is unset; the web app's Configuration page shows it read-only.
- **A project is described by its index file,** `index.yaml` or `index.json`: its name, description, tags, typed parameters and custom types. An optional values file, `values.yaml` or `values.json`, holds non-secret values that prefill an execution, and is never written back.
- **A local project is listed automatically:** any folder in `projects` with an index file, named by its folder, its description and tags read live from its index. Nothing registers it.
- **A project's feature files are the `.feature` files directly in its folder and in its sub-folders one level down,** or in a Git project's sub-path and its sub-folders one level down. Nothing deeper is read.
- **Executions live under the home,** each in `executions/<project>/<execution-id>/` with its record and its report directory. An execution keeps no copy of the project's files, only its parameter values.
- **Every read of a project goes through a root that no path can leave:** no `..` and no symbolic link that leads outside, at any depth and for the execution's whole life, even a link swapped in after the check. The one separator a feature file's name may hold is the `/` of its sub-folder. A validation reports a name that leaves the project, and an execution fails before any scenario runs.
- **Removing a project removes its executions first, then its folder,** and is refused while one of its executions runs. For a local project, that deletes the user's files.
- **A vanished folder takes its history with it.** When the server starts, the executions of a project whose folder is gone are deleted and logged.
- **The validation before an execution checks the index and the values always,** and a feature file only when it is selected.
- **One server per home is assumed.**

[Projects](@/concepts/projects.md), [Web app](@/concepts/web-app.md#projects) and [Configuration](@/reference/configuration.md#home) state the outcome.

### Alternatives considered

**A work directory separate from the home:** a second folder setting for the same purpose only adds a way to get them out of step.

**Registering local projects through Add Project:** it needs a picker and stored registrations for folders that Sauron can list by itself.

**Keeping the history of a vanished folder:** it leaves orphaned data that nothing lists and nothing can remove.

**Validating the whole project before any execution:** a broken file the user did not select would block an unrelated run.

**A file copy of the project per execution:** it copies the whole project on every run, where a Git project's commit already pins its files.

### Consequences

- Moving or backing up the home moves or backs up all of Sauron's state.
- A project outside the home cannot run from the web app; it is moved into `projects` first, or run with `sauron run`.
- The web app reads only under the home; the server's tests cover `..`, symbolic links that lead outside, symbolic links that stay inside and folders reached through a symbolic link.
- Removing a local project deletes the user's own files, and Sauron keeps no copy of them.
- A past execution of a local project shows the folder's current files: it is not reproducible from Sauron alone.
- Two servers on one home may race on removal, startup clean-up and execution names; this is an accepted limit, not a guarded case.

## Projects from Git repositories are cloned and fetched with the host's git {#adr-0012}

Sauron clones and fetches a Git project by running the machine's own git, so it reaches exactly the repositories git reaches, with the machine's credentials, and stores none of its own.

### Context

Teams keep their feature files in Git repositories, and a project lives in Sauron's home ({{ <ref id="ADR-0011" /> }}). A private repository needs credentials, which the machine already holds in git's credential helpers and SSH configuration; the user expects Sauron to work wherever git works.

A run must be repeatable and match what was checked: the commit validated, the scenarios offered for selection and the commit that runs are one. Executions run side by side, and the command line and the web app may use the same clone at once. The web app listens on loopback only, but any account on the machine can call it.

### Decision

- **The host's git does the work.** Sauron clones and fetches with the machine's git, its credential helpers and its SSH configuration, and stores, asks for and manages no credential.
- **Adding a project takes a URI, a ref and a sub-path.** The ref is a branch, a tag or a commit, `main` by default, and the sub-path is picked from the fetched tree; the name, description and tags are prefilled from the project's index. The name is unique and fixed once added. Afterwards only the ref can change, keeping the project's executions; no execution overrides it.
- **The clone is the project's folder in the home.** A marker file in its `.git` folder holds the source (URI, ref, sub-path) and the description and tag overrides, and marks the clone as Sauron's. A folder with `.git` and no marker is a local project, never fetched or reset.
- **Opening an execution fetches the ref** and hard-resets the clone to it. Validation, the scope offered for selection and the run all use that pinned commit, which the execution records with its parameter values.
- **Each execution runs in its own git worktree** at its pinned commit, in its folder, removed with it, so a later fetch never changes a running execution's files.
- **The command line runs Git projects too.** `sauron run` takes `--type local|git`, local by default, with `--ref` and `--sub-path`. It runs in a worktree of the home's clone of that URI and sub-path when there is one, recording no execution, and otherwise in a temporary clone removed after the run. It never adds a project.
- **A lock on the clone guards the fetch and the worktree's creation.**
- **Any URI git accepts is passed as given,** with no scheme allowlist.

[Web app](@/concepts/web-app.md#projects) and the Commands reference under [`sauron run`](@/reference/commands.md#sauron-run) state the outcome.

### Alternatives considered

**A Git library inside Sauron:** it does not use the host's credential helpers and SSH configuration the way git does, so a repository git reaches could fail in Sauron.

**Fetching when Start is pressed:** the run could use a commit other than the one validated and offered for selection.

**A per-execution ref override:** each execution would need its own fetch, validation and checkout for what the project's ref already gives.

**One shared checkout per project:** a fetch would change files under a running execution, or be refused while one runs.

**An exported copy of the tree per execution:** it copies the whole tree every time, where a worktree shares the clone's objects.

**Treating any folder with `.git` as a Git project:** Sauron would fetch and reset a clone the user made, dropping their edits.

**Allowing only https and ssh URIs:** set aside for any URI git accepts, with the risk accepted and recorded.

**The command line always cloning to a temporary folder:** slower on large repositories already cloned in the home.

### Consequences

- A Git project's past execution names the exact commit it ran.
- A machine without git, or without access, cannot add or run a Git project, and the error comes from git.
- Any account that can call the web app can make Sauron run git against any URI git accepts: an accepted gap of [Threats](@/specification/security/threats.md) and [Known gaps](@/specification/security/known-gaps.md).
- The command line and the server may share a clone; the lock serialises their fetches and worktree creation.

## An execution keeps only its outcome, derived once from its events, and each project keeps a bounded history in Sauron's home {#adr-0013}

An execution's outcome is decided once, from the run's events, and the web app keeps each project's finished executions in Sauron's home within a count and an age, so the history survives a restart without filling the disk.

### Context

A run tells what happened through its events; an outcome derived from a second source as well could disagree with them. The command line's exit status and the web app's state both need the outcome.

Executions live in Sauron's home with their report directories ({{ <ref id="ADR-0011" /> }}), so they survive a restart and fill the disk unless something removes them. A count alone keeps a quiet project's old executions; an age alone lets a busy project pile up. A restart can stop an execution halfway, and its record would otherwise claim to be running forever.

The log and trace pages show a scenario's files one page at a time.

### Decision

- **An outcome is derived once, from the run's events.** A run tells what happened only through its events and returns nothing but an error. The execution's final state is decided once from those events: cancelled; errored when it never started, failed to run, or never told its end; otherwise passed or failed.
- **Each execution keeps its outcome, never a run result.** The web app keeps a finished execution's state, its events' summary and its error in the home, under its project.
- **Each project keeps a bounded history.** Two limits apply per project: `web.execution_cache.number_of_records` (default 10) and `web.execution_cache.maximum_duration` (default 3 days). A finished execution goes when it is beyond the newest ones that number allows, or finished longer ago than that duration.
- **Pruning runs when an execution finishes, when the web app starts, and every hour.** Running executions never count toward the limits and are never removed.
- **Removal is whole.** Removing an execution, by pruning or by a user, deletes its record, its report directory and its checkout.
- **An interrupted execution ends errored.** When the web app starts, an execution not in a final state becomes ERRORED with the reason "interrupted: Sauron stopped". It is never resumed.
- **`sauron run` records nothing in the web app's history.** Its report is written where the command says ({{ <ref id="ADR-0010" /> }}).
- **Log and trace pages are streamed.** A page request reads the scenario's file once, keeps only that page's lines, counts the rest for the total, and stops when the request is abandoned.

[Running a project](@/concepts/architecture/sauron-cli/running-a-project.md), [Web app](@/concepts/web-app.md#executions-kept) and [Configuration](@/reference/configuration.md#web) state the outcome.

### Alternatives considered

**Keeping the run's result beside its events:** two sources for one outcome, which could disagree.

**Counting running executions toward the limit:** starting an execution could prune another one, or be refused because the project is full.

**Keeping the report folder when a record is pruned:** the disk grows with folders nothing lists.

**Age checked only when an execution finishes:** a project nobody runs keeps its old executions forever.

**Resuming interrupted executions:** scenarios change real repositories and engines, so a partial rerun is unsafe.

**Marking interrupted executions cancelled:** cancelled reads as a user's stop, not a crash.

### Consequences

- One outcome per execution: the command's exit status and the web app's state come from the same derivation.
- A project holds at most the configured number of finished executions, none older than the configured duration once the next sweep runs, plus every running one.
- A restart keeps the history: kept executions are listed again, and none stays running.
- A pruned execution is gone with its report and its checkout; a report that must outlive the limits is copied out first.
- Memory for a page of logs or traces is bounded by the page, not the file.

## A custom type applies where it is defined: the configuration everywhere, a project's to its parameters {#adr-0014}

A custom type applies only where it is defined, so that a project can narrow a value for its own parameters without changing the sentences another project, or Sauron as a whole, understands.

### Context

A plugin's sentence may take a value narrower than a built-in type allows: an environment that is one of `dev`, `staging` and `prod`, or a number of replicas from 1 to 5.

A plugin runs in a process of its own ({{ <ref id="ADR-0005" /> }}) and cannot see Sauron's configuration. Sauron, the host, resolves the types when the plugins declare their sentences, so that `validate` works without credentials.

The configuration defines custom types under `types`, and every project shares them, though a project's parameters often need values of their own: the environments one team deploys to are not another's.

A project's index holds its name, its parameters and its own `types`. Sauron's vocabulary is the same for every project and is listed with no project at hand: the vocabulary page and `sauron show vocabulary`. A type only one project defines must not change the sentences another project, or Sauron as a whole, understands.

### Decision

**Two scopes.** A type applies only where it is defined, and both places use the same keywords: a subset of JSON Schema for one simple type.

**The configuration's types apply to Sauron as a whole.** A sentence of Sauron, of a built-in or of a plugin may name one, and the vocabulary lists them beside the built-in ones.

**A project's types apply only to that project's parameters.** A parameter may take a project type, and a project type of the same name as a configuration type wins there, for that project's parameters and for no other project. Sentences never see a project's types.

**A plugin's sentence names only the configuration's types or the built-in ones.** A plugin's sentence that names a type no configuration defines refuses the plugin when it loads, naming the plugin, the sentence and the type, so every command that launches the plugins fails.

**Built-in names stay reserved.** Neither the configuration nor a project may define a type named after a built-in placeholder.

Configuration reference gives the keywords under [Configuration](@/reference/configuration.md#configuration) (`types`), Plugin SDK what a plugin author writes under [Custom placeholders](@/reference/plugin-sdk.md#custom-placeholders), and [Projects](@/concepts/projects.md) what a project is.

### Alternatives considered

**Types only in the project index:** it removes the global types that every project shares, so a type all projects use would be copied into each index.

**A project's types visible to every sentence:** the language would change with the project, so the vocabulary, which has no project, could not list the sentences a project accepts, and a plugin's sentence would fail at the first project that lacks the type instead of at load.

**A clash between a project type and a configuration type is an error:** it forbids a project from narrowing a shared type, such as allowing only the environments that project deploys to.

**A plugin defines its own types:** two plugins could define one name differently, and a plugin cannot see the configuration.

### Consequences

- A parameter's value is checked against its type, the project's when it defines one of that name, else the configuration's; the check comes with the parameter's other checks, before anything runs.
- A step's value is checked against its type once its dynamic values are filled, before the plugin is called, and the type is always the configuration's or a built-in. `sauron validate` reports a refused literal value beforehand ({{ <ref id="REQ-F-011.5" /> }}).
- A plugin whose sentence names a type no configuration defines cannot be used: it is refused at load. A type only a project defines is never a sentence's type, so no vocabulary view lists a sentence as waiting for a project.
- A project's types are checked when its index is read, with the keyword rules the configuration's types follow ({{ <ref id="ADR-0003" /> }}): a pattern must compile, bounds must leave a value, and each enumerated and example value must be one the type takes. A built-in name is refused in both places.
- The vocabulary lists the configuration's custom types beside the built-in ones, tagged "from the configuration", and no project's.
- Sauron's own sentences use built-in placeholders only.

## The web API's contract is one hand-written OpenAPI document that the tests hold the samples to {#adr-0015}

One hand-written OpenAPI document states the whole web API, and the server's tests hold every sample the API sends or takes to it, so a change on one side fails until both sides agree.

### Context

The web app's pages and the server agree on the API only through code on each side: the server's types and the pages' own decoders. A change on one side reaches the other only when a page breaks unless the contract is stated in one place.

The server's tests keep a sample of every body the API sends or takes: each response, the request that creates an execution, each error and each event of the stream. Those samples are compared with what the server writes, so they follow the code.

The documentation site is the only specification, and it publishes the CLI's schemas of the documents it exports ({{ <ref id="ADR-0009" /> }}).

### Decision

- **One OpenAPI 3.1 document is the web API's contract,** written by hand and kept beside the CLI's other schemas, so the documentation site publishes it with them.
- **It states the whole API:** every path and method, its parameters, request bodies and responses, the error body with every code it can carry, the projects of Sauron's home ({{ <ref id="ADR-0011" /> }}), and the event stream as a server-sent event stream whose every event envelope is a named schema.
- **The server's tests hold every sample to it:** each request sample against its operation's request body, each response sample against its operation's response for its status, each error sample against the error body, and each event sample, and each frame of the stream sample, against its envelope. Every route the server registers must be an operation of the document and every operation a route, and the status and body of every response the route tests receive must be one its operation declares. The document itself is validated against the OpenAPI 3.1 schema, and a sample the tests do not check fails them.
- **Since the samples follow the code and the document must accept the samples,** a change to the API on either side fails the tests until both agree.
- **The web app's types are generated from the document,** and its build fails when the generated types are stale; the decoders stay written by hand over those types.

[Web app](@/concepts/web-app.md#the-api) states the outcome.

### Alternatives considered

**No API documentation:** the documentation site must be the only specification, and an API the web app and any other client depend on is part of it.

**The API's facts inside the web app's concept page:** a page of prose cannot be checked against the samples or generate the web app's types, and it would grow with every endpoint.

**A hand-written document with no check:** nothing would stop it drifting from the server the first time one side changes without the other.

**Generating the document from the server's code:** the server's types would become the contract instead of the document, and a change to them would change the contract silently.

**OpenAPI 3.2,** which describes a stream's items natively: the validator and the type generator do not clearly support it.

**OpenAPI 3.0:** it uses an older dialect of JSON Schema, while 3.1 uses JSON Schema 2020-12, as the CLI's other schemas do.

### Consequences

- A change to a body, a path, a status, an error code or an event changes the document, the samples and the server together, or the tests fail; the web app's types follow through generation.
- The event stream's schema in the document describes each frame's data, since OpenAPI 3.1 has no way to describe a stream's items; the operation's description says so.
- The server's tests and the web app's check of its generated types enforce it.

## A verifiable supply chain {#adr-0016}

The CLI and the web app it embeds are built with pinned tools, inventoried and scanned behind one gate, because a tag can move, a dynamic binary breaks on minimal CI images and a known vulnerability would ship unnoticed.

### Context

The CLI is one Go binary that embeds the web app's bundle. It holds the tokens of the Git host and the engine ({{ <ref id="NFR-SUP-001" /> }}), and it runs where CI runs, on a developer's machine or a runner ({{ <ref id="NFR-PRT-001" /> }}). CI lints, tests, builds and scans both, and the integration tests run on a binary it built.

### Decision

The build is pinned, static and scanned, and one check gates it:

- **Pinned tools and actions.** golangci-lint is pinned to 2.14.0 and trivy to 0.76.2, and the targets that use them refuse another version. GitHub Actions are pinned by SHA and container images by digest.
- **The web app is built once, upstream.** Its bundle is linted, tested, built and scanned first, and the binaries embed it without building it again.
- **Static binaries.** Every binary is built with no cgo, for macOS and Linux on amd64 and arm64, cross-compiled in Ubuntu containers on Linux.
- **Two SBOMs under one gate.** Each binary gets a CycloneDX SBOM made by trivy, and the packages the web app's bundle ships get a second one, read from the web app's lock file with its development packages left out. trivy scans both and fails on a known HIGH or CRITICAL vulnerability, fixed or not, and on an SBOM that lists nothing. An exception is an entry with the advisory's ID, a statement and an expiry at most 90 days away. No SBOM is merged or attested.
- **One check gates the main branch.** It fails when any check it needs failed or was cancelled, and it is the only one the branch requires.
- **A stamped version.** The build sets the binary's name, version and commit, which `sauron version` prints.

### Alternatives considered

**Actions pinned by tag:** a tag can be moved, a SHA cannot.

**Dynamic (cgo) binaries:** they depend on the host's libc and break on minimal CI images.

**No vulnerability gate:** a known HIGH or CRITICAL vulnerability would ship unnoticed.

**The binaries building the web app's bundle themselves:** the bundle would be built once per target, the one the web app's checks built would be thrown away, and a failure of the web app's lint or tests would not stop the binaries.

**No SBOM for the web app's packages:** packages that ship inside the binary would be in no SBOM and no scan.

**No gating check over the others:** a check skipped because the one it needs failed would look like one skipped on purpose.

### Consequences

- There is one static binary for each of macOS and Linux on amd64 and arm64 ({{ <ref id="NFR-PRT-001.1" /> }}); a Linux binary runs on any distribution of its architecture.
- The tests run on Linux, in Ubuntu containers; the macOS binaries are built and scanned, never run by CI ({{ <ref id="NFR-PRT-001.2" /> }}), and only code that passed lint and the tests is built.
- Each binary has its SBOM ({{ <ref id="NFR-SUP-001.1" /> }}): the Go modules compiled into it, read from the build information Go embeds. The SBOM is kept whether the scan passes or not.
- A dependency with a known HIGH or CRITICAL vulnerability fails the build ({{ <ref id="NFR-SUP-001.2" /> }}), in a binary or in the web app's packages, unless an entry that has not expired excepts it.
- Nothing merges into the main branch unless the gating check passes; that the branch requires only it is a repository setting, outside the source tree.
- A failure reproduces locally: the build targets build, describe and scan one platform's binary and the web app's packages.
- `sauron version` prints `<name> <version> (<commit>)` ({{ <ref id="NFR-SUP-001.3" /> }}). The version is the one the repository declares and a suffix CI passes (`RELEASE`, `PRE-RELEASE.<n>` or `SNAPSHOT.<n>`); a local build is a `SNAPSHOT`, and a build without ldflags is `dev` (`none`).
- A run's `overview.yaml` holds the CLI's version and commit, so a report names the build that wrote it.
- The integration tests run on the `linux_amd64` binary that was built and scanned.
- The macOS binaries are not signed.

## A Git project's shared values live with Sauron's mark, over its repository's file; a local project's in its values file {#adr-0031}

A shared parameter value that Sauron is given is stored with its project: a local project's in its values file, a Git project's beside the clone's source, where a fetch never resets it and it wins over the repository's values file.

### Context

A project's values file holds the non-secret values that prefill every new execution, and a value changed while creating an execution is for that execution only ({{ <ref id="ADR-0013" /> }}). Changing a shared value meant editing the file by hand; once Sauron changes one for the user, it needs a place to keep it. A local project is the user's own folder in Sauron's home ({{ <ref id="ADR-0011" /> }}), but a Git project's files belong to its repository: a fetch or a change of ref hard-resets the clone, and Sauron's mark of the clone already holds its source and the description and tag overrides ({{ <ref id="ADR-0012" /> }}). A value is checked against its parameter's type, which the project's own types may define ({{ <ref id="ADR-0014" /> }}).

### Decision

- **A shared value is checked before it is stored.** Every value is checked against its parameter's type before anything is saved, and a save is all or none.
- **A local project's values go to its values file,** edited in place so that its comments and order stay, and created when the project has none.
- **A Git project's values go to Sauron's mark of the clone** and win over the repository's values file, which Sauron never writes. A fetch or a change of ref keeps them, and every reader of the project sees them: the web app's pages, a new execution and a command-line run in the home's clone.
- **An execution keeps the values it started with.**

[Web app](@/concepts/web-app.md#projects) and [The values file](@/reference/configuration.md#values-file) state the outcome.

### Alternatives considered

**Storing no value for a Git project:** a shared value would change only by a commit to the repository, which is the friction this record removes.

**Writing the clone's values file:** the next fetch or change of ref resets it and discards the value, and the clone holds a change the repository never sees.

### Consequences

- A Git project has two sources of shared values, read in order: the ones stored with Sauron's mark, then the repository's values file, then the index's defaults.
- A value stored with the mark is invisible to the repository and to another machine's clone of it.
- A local project's values file may be created or rewritten by Sauron; a JSON file is rewritten indented.
- Nothing guards against two servers on one home writing values at once, as for the rest of the home.

## AI agents reach Sauron's operations as tools, on its local listener or through a command of their own {#adr-0032}

An AI agent calls Sauron's operations as MCP tools, on the web app's loopback listener under the browser's rules or through `sauron mcp`, and waits for long work through bounded calls.

### Context

An operator can ask an AI agent to write feature files and run them. Without a tool interface, the agent sees Sauron only through the web API's OpenAPI document, which it must read and call by hand ({{ <ref id="ADR-0015" /> }}). The web app listens on loopback only, answers only to its own host names with its port, refuses another site's page and asks for no credential ({{ <ref id="NFR-SEC-006" /> }}, {{ <ref id="THR-010" /> }}). Executions run for minutes, and an agent's call to a tool is cut off by its client after a while. Projects live in Sauron's home; a Git project's clone is reset by a fetch ({{ <ref id="ADR-0011" /> }}, {{ <ref id="ADR-0012" /> }}).

### Decision

- **The web app's listener serves MCP at `/mcp`,** always, over Streamable HTTP with no session, behind the same checks as every other path: loopback only, the exact host name and port, the Origin, a JSON body. It asks for no credential, as the API does.
- **The tools are the web API's operations an agent needs, and the vocabulary,** each the same operation the API calls, so a tool and its endpoint never differ. A tool's error is a tool result, masked as every output is ({{ <ref id="ADR-0024" /> }}).
- **Long work is waited on, not polled:** a wait tool blocks until the execution's state changes, it ends, or a timeout of at most 50 seconds, and reports progress while it waits.
- **`sauron mcp` serves the same tools on its standard input and output,** without the web app, running its executions itself and keeping none. It refuses to start while a Sauron server answers on the configured port, and names the address to use.
- **Sauron writes no feature file.** The agent writes a local project's folder, or pushes a Git project from its own checkout and fetches it.
- **A removal asks for no confirmation:** a server with no session cannot ask the user, so those tools are marked destructive, and a client may ask its user before calling them.

[AI agents](@/concepts/ai-agents.md), [Connect an MCP client](@/tasks/connect-an-mcp-client.md), [Web app](@/concepts/web-app.md#how-it-is-reached) and [Commands](@/reference/commands.md#sauron-mcp) state the outcome.

### Alternatives considered

**A stdio command that maps each tool onto the REST API:** every tool is written twice, and it needs the server running.

**A stdio command that bridges to the HTTP endpoint:** an extra hop, and it still needs the server.

**No MCP, agents read the OpenAPI document:** less discoverable; every agent learns the API by hand.

**Resource subscriptions with sessions:** stateful, adds concurrency, weak client support.

**MCP Tasks:** too new, little client support.

**One blocking call that runs an execution to its end:** clients cut a tool call off before an execution ends.

### Consequences

- Any account, program or AI agent on the computer can call the tools while Sauron runs, as with the API; {{ <ref id="THR-010" /> }} carries it.
- A tool added to the web API is a decision to add it here too; the tool list is pinned by a test.
- `sauron mcp` refuses to start while a server answers on the port; a server started afterwards runs alongside it, sharing the home's projects but no executions. Executions made through `sauron mcp` end with it.
- Removing a project or an execution through an agent has no confirmation from Sauron, as [Known gaps](@/specification/security/known-gaps.md) lists.

## A project's feature files are read up to one sub-folder deep, each named by its path {#adr-0033}

A project's feature files may sit one sub-folder deep, each named by its path in the project and reported under its folder, so a project with many feature files can be organised in folders.

### Context

Every project lives in a folder of Sauron's home ({{ <ref id="ADR-0011" /> }}). With feature files read only at the root of that folder, a project with many of them cannot group them by area, team or service. Sauron identified a feature file by its file name, the selection of an execution named feature files that way, and the report puts each scenario in `[<project>/]<feature>/<scenario>/` ({{ <ref id="ADR-0010" /> }}). Projects in use hold their feature files at the root, and their reports and selections must not change.

### Decision

- **A project's feature files are the `.feature` files directly in its folder and in its sub-folders one level down,** or in a Git project's sub-path and its sub-folders one level down, for `sauron run`, `sauron validate` and the web app alike. A hidden folder (named `.…`), a folder deeper than one level and a folder reached through a symbolic link are ignored, and nothing reports them. A sub-folder that cannot be read is skipped like a hidden one.
- **A feature file is named by its path in the project,** with `/` between folder and file: `a.feature` at the root, `sub/a.feature` in the sub-folder `sub`. A bare file name names only the file at the root. The feature files are taken in the order of their paths, sorted.
- **A feature file in a sub-folder reports under its folder:** the scenarios of `sub/a.feature` are in `<project>/sub/a.feature/<scenario>/` of the report directory, the file's extension kept so that no scenario folder of a root file (`sub.feature`'s `<project>/sub/<scenario>/`) can hold them.

[Units of test](@/concepts/units-of-test.md#units-of-test), [Projects](@/concepts/projects.md), [Web app](@/concepts/web-app.md#projects) and [Report directory](@/reference/report-directory.md#folders) state the outcome.

### Alternatives considered

**Keep feature files at the root only:** it leaves the problem this record solves.

**Feature files at any depth:** nested folders make paths, the report's folders and the selection of scenarios harder, with no need beyond one level of grouping.

**Sub-folders read only when a key of the index asks for it:** a second behaviour to state, test and remember, where a project with no sub-folder reads the same either way.

**A sub-folder file reporting under `<project>/sub/a/`, a suffix added on a clash:** a root `sub.feature` holds its scenarios in `<project>/sub/`, so a folder can land inside a scenario's folder, which the suffix on a taken path does not prevent.

**Refusing a root file named like a sub-folder:** it rejects a valid layout to keep the report's folders apart, where keeping the extension does that alone.

### Consequences

- A second level of folders is not read, and nothing warns that it is not.
- Two files of the same name in different folders are two feature files: `a.feature` and `sub/a.feature` never name each other, and a selection that names `a.feature` takes only the one at the root.
- A project whose feature files are all at the root lists, selects and reports exactly as it did with root files only; its past executions read the same.
- The report's folder of a feature file in a sub-folder has one more level; the rule that suffixes a folder whose path is another's applies to the whole path.

## A scenario may name the preset of parameter values it runs with {#adr-0034}

A scenario may name, by a tag, a preset: a file of the project that sets parameter values, so scenarios for different stages run in one execution; a run may name one for the scenarios that name none.

### Context

{{ <ref id="ADR-0002" /> }} keeps where and how a scenario runs in the configuration, the repository, the engine, the timeouts and the cleanup, and rejected scenarios that name their environment. A value that changes between runs is a parameter ([Parameters](@/reference/configuration.md#parameters)), and every scenario of a run reads the same value: scenarios for `dev` and for `staging` need two runs, each given its values by hand.

A project's parameters are typed ({{ <ref id="ADR-0014" /> }}). The web app sets a project's shared values, a Git project's in Sauron's mark of the clone, because a fetch or a change of ref hard-resets the clone ({{ <ref id="ADR-0031" /> }}). AI agents reach the web app's operations as tools ({{ <ref id="ADR-0032" /> }}).

### Decision

**A scenario may name a preset, and a preset is a file of the project.** The tag `@sauron_preset_<name>` names the file `<name>.preset.yaml` (or `.json`) directly inside the project's folder; [Preset files](@/reference/configuration.md#preset-files) gives the rule a name follows. The tag goes where a group's tag goes ({{ <ref id="ADR-0001" /> }}), and a Scenario's tag wins over its Feature's.

**A run may name a preset for all its scenarios, and a scenario's own tag wins over it.** `sauron run --preset <name>`, or the execution's request, names the run's preset; a scenario tagged with a preset reads its own preset and never the run's.

**A preset sets parameter values, nothing else,** never the repository, an engine, a timeout or the cleanup. The first source that has a value wins: the value the run is given (`--set`, or the execution's request), the scenario's own preset, the run's preset, the value set in the web app, the values file, the index's default. A parameter a preset sets with no declaration is a string.

**A preset's values may be filled when the project is read, from fixed data only:** `.HTTP.Servers` and `.Date`, filled once before the value is checked against its parameter's type. A preset value that names anything only a run knows (`.Git`, `.MergeRequest`, `.Workflow`, `.Values`, `.Files`, `.Parameters`) is a problem `validate` reports. The history keeps the filled value.

**The web app's Presets tab and the MCP tools manage presets by writing the preset files,** local or Git. A Git project's preset files are written in its clone and never committed or pushed; a fetch or a change of ref discards them.

**The history and the report record each scenario's preset, its own or the run's, and the values it ran with.**

[Parameters](@/reference/configuration.md#parameters), [The values file](@/reference/configuration.md#values-file) and [Web app](@/concepts/web-app.md#projects) state the outcome.

**Effect on other records.** {{ <ref id="ADR-0002" /> }} states the preset rule this record sets. {{ <ref id="ADR-0014" /> }} and {{ <ref id="ADR-0031" /> }} hold unchanged; a preset is one more source above the values the latter sets.

### Alternatives considered

**The run picks the stage** (a `--stage` option): every scenario of a run would still share one stage.

**Both a tag and a run option, the run's option winning:** a reader of a feature file could not tell from its tag which values a scenario runs with. With the scenario's tag winning, the tag a reader sees always holds, and the run's preset fills only the scenarios that name none, so a whole run can move from one stage to another without editing its feature files.

**Naming it an environment, a profile or a stage:** "environment" is what {{ <ref id="ADR-0002" /> }} keeps for the configuration, "profile" suggests settings beyond values, and "stage" suggests a deployment pipeline; a preset is only a named set of parameter values.

**One values file per preset** (`values.<name>.yaml`): it reads as a variant of the values file, whose place in the precedence differs.

**One file of every stage** (`stages.yaml`): every edit of one preset rewrites the others' file, and a preset cannot be added or removed as a file of its own.

### Consequences

- In one execution, a scenario tagged with a preset reads that preset's values, and a scenario with no tag reads the run's preset when the run names one, else the project's values.
- A run that names a preset no file holds is refused before any scenario runs.
- `validate`, `run` and the web app report, with its line, a preset value its parameter's type refuses once filled. A preset file no scenario names is fine.
- A Git project's preset edits stay in its clone until the next fetch or change of ref; keeping them means committing them by hand.
- The configuration's `security` and secrets are never reachable from a preset's fill.
- Nothing guards against two web apps or agents on one home writing a preset at once, as for the rest of the home.

## A scenario may put plain project variables in place for its run {#adr-0035}

A scenario may set plain variables, never secrets, on its project's CI while it runs, since a run a push starts carries none of its own; the cleanup puts them back.

### Context

{{ <ref id="ADR-0002" /> }} keeps where and how a scenario runs in the configuration, and lists what a scenario leaves behind: branches, merge requests, runs. Each is the scenario's own, so the cleanup undoes it without touching anything another run uses.

A scenario passes variables only to a run it starts itself, as pipeline variables, inputs or template parameters ([Variables](@/reference/language.md#variables)). A run that a push or a merge request starts reads what the project holds, and some pipelines need a project variable to be set. GitLab may also refuse pipeline variables to every role, a project setting that is the default on GitLab.com for namespaces made since GitLab 17.7.

### Decision

**A scenario may set variables on its project, with `the project has the variables {table}`,** before the push or merge request that starts the run. A variable is plain: on GitLab a CI/CD variable of type variable, neither masked, hidden nor protected, for every environment; on GitHub a repository variable of Actions. Its value is never a secret, and the language says so: it shows in the project's settings, the job logs and the report.

**Sauron never changes a variable that may hold a secret.** Every row is checked before the first is written: a GitLab variable of that name that is masked, hidden, a file or scoped to another environment fails the step and changes nothing. A plain variable is overwritten, and on GitLab made unprotected.

**The cleanup always restores the project:** a variable the scenario created is deleted, and one it overwrote gets its old value and protection back, whatever the cleanup setting of merge requests says.

**The sentence needs the repository's own CI;** `validate` reports it with another engine.

[Variables](@/reference/language.md#variables) and [Permissions](@/reference/permissions.md) state the outcome.

**Effect on other records.** {{ <ref id="ADR-0002" /> }} lists the project's CI variables among what a scenario leaves behind and its cleanup undoes.

### Alternatives considered

**Check only that the variables exist,** failing early when one is missing: no shared state and no extra role, but the operator would still set every variable by hand before each run.

**A variable scoped to the scenario,** through an environment of its own: it reaches only jobs that declare that environment, and GitHub has no such scope.

**Masked variables and secrets:** a masked and hidden GitLab variable and a GitHub secret cannot be read back, so an overwritten one could not be restored, and a value that is secret would reach the report.

**A guard between the scenarios of one run** that set the same variable: new concurrent machinery for a case the operator controls by how the scenarios are written.

**A doc string instead of a table:** every other sentence that takes variables takes a `name` and `value` table.

### Consequences

- A scenario whose pipeline starts on a push can give that pipeline the values it needs, with no step by hand.
- The token needs more: GitLab's Maintainer role, and GitHub's Variables permission, for the scenarios that use the sentence.
- While a scenario runs, every run of the project reads its variables, a person's included. Two scenarios that set one variable at the same time see the last value written, and the first cleanup restores it for both.
- A process killed before its cleanup leaves the variables set, and they stay until someone resets them.

## The CLI drives a running Sauron through its web API, and runs in process only where none is running {#adr-0039}

Commands about projects and executions ask the running Sauron, so the terminal and the web app share one history; with no server, a project run runs in process, and a lock keeps the home to one writer.

### Context

Sauron's home holds every project and every execution ({{ <ref id="ADR-0011" /> }}), and the server keeps each project's bounded history there ({{ <ref id="ADR-0013" /> }}). The web app reaches the server through one contract, its web API ({{ <ref id="ADR-0015" /> }}), which answers only on the computer's own loopback address. `sauron run` keeps no execution, so a run from the terminal never shows in the web app's history, and the terminal cannot list, follow, stop or remove the web app's executions. Records assume one server per home: two writers race on removal, on the clean-up at start and on execution names, and a server that starts mid-run marks the run errored.

### Decision

**The commands that read or change projects and executions call a running Sauron through its web API.** Listing, describing, following, stopping, retrying, adding and removing reach the server that `--server` names, by default the loopback address and the port of the configuration. `--server` takes only a loopback host, so the server's security chain is unchanged. A command that needs a server and finds none fails with its own exit status and says how to start one.

**A run of a project is handed to the server when one answers, and runs in the command's own process when none does.** Either way the execution is kept in the home, in the same form, and the server lists it once it runs. A run of a folder, of one feature file or of a Git address runs in process and is not kept, as before. Validating a folder and reading the built-in vocabulary need no server.

**One process writes to the home at a time.** The server and an in-process run of a project take an exclusive lock in the home for as long as they write, and the lock names the process that holds it; a lock whose process is gone is free. A server that finds the lock held refuses to start and names the run that holds it. A run that finds it held and no server answering refuses too.

**An execution is addressed by its name within its project,** the name the run was given, as the web app shows it.

[Commands](@/reference/commands.md) and [Web app](@/concepts/web-app.md#executions-kept) state the outcome.

**Effect on other records.** {{ <ref id="ADR-0011" /> }} assumed one server per home; the lock now holds the home to one writer.

### Alternatives considered

**The CLI reads and writes the home itself, with no server:** two processes would write one history with nothing between them, and the terminal could not follow or stop an execution the web app started.

**Every command needs a running server:** a pipeline would have to start one before any run, and a machine with no browser would serve a web app nobody opens.

**A run waits for the lock instead of failing:** a run would hang behind a server nobody stops, with no output that says why.

**A server on another computer:** the web API answers only its own computer, and opening it to others changes its security chain.

### Consequences

- An execution started from the terminal shows in the web app's history, and one started in the web app can be listed, followed and stopped from the terminal.
- A command that reads executions or projects fails when no server answers; validating a folder, running a folder or a file, and reading the vocabulary still work alone.
- A run of a project from a pipeline keeps its execution in the home whether or not a server runs, so the pipeline's home grows to the configured retention.
- A server started during an in-process run fails at once; it starts once the run ends.
- A process killed without releasing the lock leaves it behind until its process id is free, and a reused process id holds it until that process ends.
