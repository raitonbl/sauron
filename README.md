# Hecate

Hecate is a CLI that tests CI/CD workflows (GitHub, GitLab, Argo Workflows) with scenarios written in a closed Gherkin vocabulary. The product specification is the claude.ai doc "Hecate: product specification" (https://claude.ai/artifact/UENjj4ZPWKSWyMqBXUKQyJ).

**Status:** the engine is a skeleton that answers "not implemented". The GitLab and GitHub providers implement every repository and engine sentence, and the Argo Workflows provider implements every engine sentence, but none of them is wired into the engine yet.

The rules the code follows are in [CONSTITUTION.md](CONSTITUTION.md).

## Repository layout

A monorepo of three independent Go 1.27 modules. There is no `go.work`: it is git-ignored, so create one locally if your IDE needs it.

- `cli/` (`github.com/delfimarime/hecate/cli`) is the binary (see [Architecture](#architecture)).
  - `cmd/main.go` is the entry point; everything else is under `internal/`: `app`, `cmd`, `engine`, `usecase` and `integration` (with `runtime`, `service`, `plugin` and `builtin`).
  - It builds against the sibling `plugin-sdk/` (see the dependency rules in the Constitution), so `go install …/cli/cmd@version` does not work; `make cli/build` is the build.
- `plugin-sdk/` (`github.com/delfimarime/hecate/plugin-sdk`) is what a plugin author imports to write an extension, and what Hecate and a plugin agree on (see [Extensions and plugins](#extensions-and-plugins)):
  - `api/hecate/extension/v1/` (with `buf.yaml`, `buf.gen.yaml` at the module root) is the wire spec;
  - `extension`, `step`, `step/expression` and `protocol` (with the generated `protocol/extensionpb`) are public;
  - `pkg/watch` is a general-purpose library with no Hecate concept in it;
  - `internal/relay` and `internal/wire` are the SDK's own.
- `integration-test/` (`github.com/delfimarime/hecate/integration-test`) runs the built binary against its fixtures:
  - `testdata/book/<name>/` holds books;
  - `testdata/singleton/` holds single feature files such as `broken.feature`.

  It will run against the public GitHub service; that setup is still to do.

## Commands

Run them from the repo root; the root `Makefile` delegates `make <component>/<target>` to `<component>/Makefile` (`cli`, `plugin-sdk`, `integration-test`).

```sh
make cli/build              # bin/hecate with ldflags (package.json version + VERSION_SUFFIX, git hash)
make cli/test               # go test -race ./...
make cli/cover              # coverage profile + total (mock packages are left out)
make cli/lint               # golangci-lint 2.14.0
make cli/dist               # bin/<GOOS>_<GOARCH>/hecate for one platform (GOOS, GOARCH default to the host's); static, no cgo
make cli/sbom               # CycloneDX SBOM of that platform's binary in cli/sbom/ (trivy 0.76.2)
make plugin-sdk/test        # go test -race ./...
make plugin-sdk/cover       # coverage profile + total (mock packages are left out)
make plugin-sdk/lint        # golangci-lint 2.14.0
make plugin-sdk/proto       # buf lint + generate the plugin gRPC code from plugin-sdk/api/ (buf 1.50.0, via go run)
make integration-test/test  # needs make cli/build first, or HECATE_BINARY=<path>
```

To run a single test: `cd cli && go test -race -run 'TestUseCaseExecute$' ./internal/usecase/run/`.

## Using Hecate

### Commands and flags

- `hecate run <path>...` runs the scenarios and prints each unit's verdict and each scenario's outcome (`passed`, `failed`, `errored`, `skipped`). It exits non-zero when a unit did not pass.
- `hecate validate <path>...` parses the feature files without calling any service and, when the engine (the default one, or `--engine`) is not the repository's own CI, reports each Git-only step. It exits non-zero when a file is invalid.
- `hecate version` prints the name, version and commit. A build without ldflags is `dev` (`none`).

| Flag | `run` | `validate` |
|---|---|---|
| `--config <file>`, `--set key=value` (repeatable), `--engine <name>` | yes | yes |
| `--repository-{kind,url,token}`, `--parameter name=value` (repeatable) | yes | no: rejected as unknown |
| `--output-dir <dir>` | yes | no |

**Signals:** the first SIGINT or SIGTERM cancels the run. Scenarios that have not started are skipped (outcome `skipped`); those running still clean up. A second signal kills the process.

### Units of test

A path given to a command is either a **book** or a **feature file**.

- **A book** is a directory.
  - Its feature files at the root, and those directly inside each immediate subdirectory, form one unit; deeper directories are ignored.
  - A book passes or fails as a whole.
  - Its logs go to `<dir>/<book>/[<subdir>/]<feature>/<scenario>.log`.
- **A feature file** given directly is a unit on its own, logged to `<dir>/<feature>/<scenario>.log`.

### Configuration

**Sources**
- `--config` names a file, and `--set key=value` overrides single keys; the `run`-only flags win over `--set`.
- Environment variables use the `HECATE_` prefix: the binary's name in upper case.
- `run` and `validate` always decode the configuration, so a bad `--config` fails them.
- An unknown key is rejected.

**`repository`:** exactly one, with `kind` (`gitlab` or `github`), `url` and `token`.
- Overridden by `--repository-{kind,url,token}` and `HECATE_REPOSITORY_*`.
- GitLab with no `url` is gitlab.com.
- GitHub with no `url`, `github.com` or `api.github.com` is the public service; any other url is GitHub Enterprise.

**`engines`:** named. Each engine is either:
- `$ref: repository`, the repository's own CI; or
- `kind: argo-workflows`, with a required `url`, `namespace` and `refParameter` (the template parameter that receives the branch or commit SHA), and an optional `token`.

**Which engine runs:** the scenarios of a command run on one engine.
- Any engine may say `default: true` (false when absent); at most one may.
- The engine is the one `--engine <name>` names (it must be configured), else the default. A single engine is not the default unless marked.
- With neither, the repository's own CI runs.

**`execution`**
- `concurrency`: scenarios run at once (default 1).
- `scenario_timeout`: how long a scenario may take (default 30m).
- `post_execution_cleanup.enabled` (default true): whether a scenario's merge requests are closed once it has run. The rest of the cleanup always happens, passed or failed, timed out or interrupted: the test branches are deleted, and unfinished pipelines, workflow runs and Argo workflows are cancelled or stopped. A commit on an existing branch is never undone.

**Parameters:** a run's own values, which scenarios read as `{{ .Parameters.<name> }}`.
- Given with the repeatable `--parameter name=value`, or `HECATE_PARAMETER_<NAME>` (the name arrives in lower case); the flag wins.
- A name is letters, digits and underscores. They are never in the configuration file: a `parameters` key there is rejected.

**`log.level`:** default `info`; env `HECATE_LOG_LEVEL`.

**`home`:** Hecate's own directory; default `~/.hecate`; env `HECATE_HOME` (the binary's name, upper case, then `_HOME`). A leading `~` is expanded.

**`plugins`:** every plugin must be declared, by name:

```yaml
plugins:
  registry:
    file: registry.plugin   # absolute, or relative to <home>/plugin/
    settings:               # optional; passed to the plugin's Factory
      url: https://nexus.local
```

- `file` is required. It must exist and be executable, or every command that reads the configuration fails, naming the plugin.
- viper lowercases map keys, so plugin names and setting keys reach the plugin in lower case (`authToken` arrives as `authtoken`).
- `--set plugins.<name>.settings.<key>=<value>` works; the environment cannot declare plugins or settings.

### The language

**Engines and timing**
- A scenario never names its engine or repository: the configuration does.
- There is no `within`. How long a workflow or a job may take is the scenario's to say (`should take at most`).
- `execution.scenario_timeout` bounds each scenario. A scenario that runs out of time still cleans up.

**Variables:** starting a workflow on the branch or the commit, and `a user triggers job`, each have a second sentence ending in `with the variables:` and a `| name | value |` table. GitHub dispatches them as inputs, GitLab as pipeline or job variables, Argo as the template's parameters or a suspended step's outputs. A push, a merge request and a start on the merge request take none.

**Typed values:** a value is checked before the method runs, and a value that is not valid fails the step naming its placeholder (`{status}: step: "DONE" is not a service.Status: service: unknown status`, `{glob} "…": …`).
- `{glob}` (`using workflow`, `a new branch matching`) is a quoted glob: `*` matches any run of characters, `/` included, and `?` one character; `[`, `]` and `\` are refused. `using workflow ""` selects every run.
- `{regexp}` must compile, `{url}` must be absolute, and `{status}` must be a known status.
- The tables (variables, artifacts, jobs) must have their header; a jobs table's start modes and statuses must be known.

**Dynamic values:** any value of a sentence, a table cell or a docstring may hold a Go template, filled when the step runs, before its value is converted.
- In a quoted value (`the project "{{ .Parameters.project }}"`), in each quoted item of a list, or bare where the placeholder is unquoted (`at most {{ .Parameters.limit }}`), except `{status}`, `{bool}`, `{[]bool}` and an enum.
- The namespaces:
  - `.Parameters` (the run's parameters);
  - `.Configuration`/`.Config`, the configuration's public view (`config.Configuration.Public()`): the repository's `kind` and `url`, each engine's `kind`, `url`, `namespace`, `refParameter` and `$ref`, and `execution`. It never holds a token or plugin settings;
  - `.Repository` and `.Engine` (`Kind`, `URL`; the engine's `Name`, and `Namespace` for Argo);
  - `.Git` (`Branch`, `Commit.SHA`/`ShortSHA`, `Event`, `At`), `.MergeRequest` (`ID`, `URL`) and `.Workflow` (`ID`, `URL`), once a step has produced them;
  - `.Values`/`.Execution.Values`, the scenario's shared values.
- No logic: only fields and the functions `trunc`, `lower`, `upper`, `replace`, `trimPrefix`, `trimSuffix`, `regexQuote` and `printf`. A missing value fails the step, naming it; there is no default. A literal `{{` is written `{{"{{"}}`.

**Git-only sentences:** `the workflow is started on the merge request` and `a workflow should (not) be triggered` need the repository's own CI as the engine (`$ref: repository`). With another engine they fail with `integration.ErrNotGitEngine` when they run. `hecate validate` reports each of them beforehand (`validate: line N: scenario "…": "…": integration: …`) when the engine is not the repository's own CI: the default engine (`default: true`), or the one `--engine` names, as in `run`; an unknown name is an error. With no default and no `--engine`, the repository's own CI runs and there is nothing to report.

**What each provider does not support** (the specification's Service support tab):
- GitHub: no stage, no job artifacts, no start on a pull request, approvals without variables.
- GitLab: no workflow artifacts.
- Argo: no stage, no `CANCELED`.

### Telemetry

**Logs**
- ECS JSON on stderr; stdout is the command's output.
- Tagged with `service.name` and `service.version`.
- At debug, every HTTP request logs a line: `http.request.method`, `url.full` (without credentials or query), `http.response.status_code`, `event.duration`, and the trace.

**Traces** are OpenTelemetry, off unless `OTEL_TRACES_EXPORTER` names an exporter:
- `otlp`: over `OTEL_EXPORTER_OTLP_[TRACES_]PROTOCOL`, `grpc` or `http/protobuf` (the default). The exporters read the other `OTEL_EXPORTER_OTLP_*` themselves.
- `console`: JSON on stderr.

**Spans:** each command is one root span named by its path (`hecate run`). Nested under it:
- `discover`;
- `parse`, per file;
- every HTTP request;
- every gRPC call to a plugin.

Plugins receive none of Hecate's environment, `OTEL_*` included. They continue the trace from each call's `traceparent` and send their spans back to Hecate, which exports them with its own (see [Extensions and plugins](#extensions-and-plugins)).

## Glossary

| Term | Meaning |
|---|---|
| Feature / Scenario | A Gherkin file, and one test in it. |
| Step | One sentence of a scenario, with its block (a table or a doc string). The SDK's `step` package holds what a step works with: the value types and the run so far. |
| Sentence | A step of the closed language, declared as an expression. |
| Expression | How a sentence is written: words and typed placeholders, such as `job {string} should take at most {duration}` (`step/expression`). |
| Parameter type | A placeholder's type (`string`, `glob`, `regexp`, `status`, `duration`…), which names the one Go type its value delivers; `{table}` and `{docstring}` are blocks, not parameters. |
| Runtime | How a step runs: the binder, the dynamic values and the State (`integration/runtime`). Generic: what is service-specific is injected. |
| Binder | What turns a step's text into a typed call: it captures each value, fills its dynamic values, decodes or converts it, and calls the bound method (`runtime.Binder`). |
| Repository | The Git host project a scenario changes: branches, staged files, commits, merge requests. |
| Engine | What runs workflows and is asserted on: jobs, logs, artifacts, status. |
| CI | An engine that is the repository's own (GitLab CI, GitHub Actions); it reacts to Git events. |
| GitEngine | The contract of an engine that follows Git events. |
| Service | An outside system a scenario drives (GitLab, GitHub, Argo Workflows): its contracts in `integration/service`, with their building blocks `lifecycle` and `expect`, and the built-in implementations in `builtin/*` (`gitlab`, `github`, `argo`). A built-in implementation is also called a provider. |
| Lifecycle | What a service keeps for one scenario: the worktree it edits, the runs it follows and what it must undo (`service/lifecycle`). |
| Driver | One scenario's repository and engine combined, as the grammar binds them; it also cleans up after the scenario. |
| State | One scenario's shared memory: values, the GitRef and the Workflow. Writable only while a step runs. |
| Role | The part of the State a component may touch (`RepositoryState`, `EngineState`, `CIState`). |
| GitRef | What the repository last produced: branch, SHA, event, merge request. |
| Workflow (run) | The pipeline or workflow execution the engine started or found. |
| Dynamic value | A `{{ … }}` template in a step, filled from the run context and the State before the method runs. |
| Run context | Read-only facts of the run: parameters, public configuration, repository, engine. |
| Extension | An out-of-process plugin adding sentences over gRPC, built with `plugin-sdk`. |
| Plugin | The process hosting an extension (go-plugin). |
| Protocol | What Hecate and a plugin agree on: the handshake, the generated gRPC code, the codec and trace propagation (`plugin-sdk/protocol`). |

## Architecture

All paths below are under `cli/`, except in [Extensions and plugins](#extensions-and-plugins).

### Entry point and wiring

- **`cmd/main.go`** holds `AppName`, `AppVersion` and `AppHash` (defaults `hecate`, `dev`, `none`), set with `-ldflags`. `AppName` also sets the environment prefix.
  - It runs the root command with `ExecuteContext` on a `signal.NotifyContext` of SIGINT and SIGTERM. Once the first signal cancels it, the default handling is restored, so a second signal kills.
- **`internal/app`** is the application's core: what every invocation shares, whatever runs on it.
  - **The base graph** (`app.newFxOptions`): the `config.BuildInfo`, `afero.Fs` (`afero.NewOsFs`), the configuration, telemetry and the `*http.Client`. The client starts plain, with no timeout of its own (the request's ctx bounds it), and every member of the graph's `http.client` group, a `func(*http.Client)`, configures it.
  - **The lifecycle:** `app.Execute[T]` takes the build, a function and extra `fx.Option`s. It creates the fx application of the base graph and those options, starts it, calls the function with the use case `T`, and stops it, even on failure, on a ctx cut from the command's cancellation. A constructor that fails is reported by its own error (`dig.RootCause`).
  - **The root span:** the root command's `PersistentPreRun` records the command path (`app.WithCommand`), and `Execute` opens the root span with it, on the graph's `trace.TracerProvider` (a no-op when the graph has none), and ends it with `telemetry.End(span, err)`.
- **`internal/app/config`** loads `Configuration`.
  - Its sources are `config.Option`s: `WithFile`, `WithOverrides`, `WithEngine`, `WithParameters`. `config.WithSources(opts...)` supplies them to the graph as an `fx.Option`; without it, only the defaults and the environment are read.
  - `Configuration.validate` checks the shape on load.
  - `Configuration.Engine()` returns the selected engine (`EngineName`).
  - `Configuration.Public()` is the credential-free view, tested to hold no token; it is the only view of the configuration templates see.
- **What a command adds:** the configuration's sources, the engine (`engine.NewFxOptions`) and its use case, passed as extra options to `app.Execute`. fx builds everything else, and only what the use case needs.
- **`internal/app/telemetry`**:
  - provides the `*zap.Logger` (ECS encoder, `go.elastic.co/ecszap`), which is also fx's event logger, logging fx events at debug;
  - provides the OpenTelemetry `trace.TracerProvider`. It is built with the graph; its batch processor and exporter are created when the application starts, with the start's ctx, and flushed when it stops. With traces off it is a no-op. It is injected, never installed as OpenTelemetry's global;
  - provides the `telemetry.Relay` of the plugins' spans, which feeds the same processor (nil with traces off);
  - joins the `http.client` group with a `func(*http.Client)` that wraps the client's transport (`HTTPTransport`): each request records a span and is logged, inside that span;
  - offers `GRPCClientHandler` for the calls to plugins, `End(span, err)`, and `WithTrace(ctx, logger)`, which adds `trace.id`/`span.id` to a log line.

### Commands and use cases

- **`internal/cmd`:** each command is a handler (`run`, `validate`) that calls `app.Execute` with a sub-function (`runWith`, `validateWith`), the engine and its use case. The sub-function prints the use case's result.
  - `sourceFlags` (`--config`, `--set`) and `engineFlag` (`--engine`) are bound on both commands; `targetFlags` (`--repository-*`, `--parameter`, and the `engineFlag`) on `run` only. Their `config.Option`s come after the source flags', so they win over `--set`.
- **`internal/usecase`:** `usecase.UseCase[R, O]` is the one contract; each use case is in `internal/usecase/<name>`, with its `Request`/`Result` and a `NewUseCase`.
  - The run use case hands its request to the orchestrator.
  - The validate use case parses with the same `language.Parser` and `orchestrator.Discovery` as the orchestrator. When the selected engine is not the repository's own CI, it reports each step that `integration.GitOnly` matches; it is the one importer of the integration root outside `internal/integration`. `validateWith` indents each further line of a feature's error under it.

### Engine (`internal/engine`)

`engine.NewFxOptions` composes the language `Parser`, the orchestrator and the executor.

- **`orchestrator`** decides how paths run.
  - A `Discovery` (`NewDiscovery(fs, tp)`) resolves paths into units (`orchestrator.Unit`).
  - `Run` parses every feature before anything runs, writes the scenario logs, and hands each unit to the executor as one execution.
- **`executor`** runs a collection of `language.Feature`s as one Gherkin execution on `cucumber/godog`.
  - It handles the execution's hooks (before/after scenario and step), logs and concurrency, and knows nothing of books.
  - It sets each scenario's deadline when the scenario starts, and lifts it for the AfterScenario hooks, which run on a ctx cut from the run's cancellation.
  - Once the ctx is cancelled, a scenario that has not started is recorded as `OutcomeSkipped`, with no log and no hook.
  - With no vocabulary wired yet, every scenario errors with `executor.ErrNotImplemented`.
- **`language`** is the Gherkin model only: `Parser` (`NewParser(fs, tp)`) parses `.feature`/`.gherkin` files with `cucumber/gherkin`.
  - A `language.Feature` is a file's contents and its pickles.
  - A `language.Scenario` is a `*messages.Pickle` plus its `Source` (book and path).

### Contracts (`internal/integration/service`)

One file per role. Every method receives typed values (see the binder below):

- **`Repository`** (`repository.go`) is the one Git host:
  - the project and the branch in context (created lazily): `Branch`, `NewBranch`, `NewBranchMatching(ctx, step.Glob, base)`;
  - the merge request and staged changes: `FileIsStagedWith`, and `VersionIsStaged(ctx, eco, path, version)` for every version-staging sentence (`Ecosystem` is `npm`, `maven`, `go` or `go toolchain`; an empty path is the root manifest);
  - the Git events: `CommitIsPushed`, `MergeRequestIsOpenedInto`.
- **`Engine`** (`engine.go`) runs workflows: `UsingWorkflow(ctx, step.Glob)`, the starts on a branch or a commit and `UserTriggersJob` (each taking `[]service.Variable`, nil without a table), and every expectation (`service.Status`, `[]string` artifacts, `[]service.JobRow`, `*regexp.Regexp`), with the negated ones `NoJobShouldExist`, `JobLogShouldNotContain` and `JobLogShouldNotMatch`.
- **`GitEngine`** embeds `Engine` for the repository's own CI. It adds `WorkflowIsStartedOnMergeRequest`, `WorkflowShouldBeTriggered` and `NoWorkflowShouldBeTriggered`. Argo Workflows is a plain `Engine`.
- **The roles** (`state.go`) are the parts of the scenario's State each provider sees:
  - `RepositoryState` (`WithGitRef`): the repository records a `step.GitRef` (branch, commit, `MergeRequest{ID, URL}`, last Git event and its time);
  - `EngineState` (`GitRef`, `WithWorkflow`): the engine reads the GitRef and records the `step.Workflow{ID, URL}`;
  - `CIState` is both, for the repository's own CI.
- **`status.go`** is the status model: `Status` (its `UnmarshalText` is `ParseStatus`, so a `{status}` converts with no decoder), `ParseStatus`, `Reached(got, want)`, `Finished(st)`, `StartMode`.
- **`tables.go`** holds the table schemas: `Variable`, `JobRow`, and `ReadVariables`/`ReadArtifacts`/`ReadJobRows`. They fail with `step.ErrTable` on a missing table or header. The binder uses them as decoders; providers never read a table.
- **`mock/`** (`servicemock`) holds `MockBased{Repository,Engine,GitEngine,RepositoryState,EngineState}`.

### Service building blocks (`internal/integration/service/lifecycle`, `service/expect`)

The rules every built-in provider shares, so a provider implements only the calls to its service. `lifecycle` is one package; its names carry what they are, so none repeats the package (`lifecycle.Undo`, `lifecycle.Runs`).

- **`lifecycle.Worktree`** (`worktree.go`, `staging.go`) implements every repository sentence except `Project`: the branch in context (lazy), the merge request, staging and the manifest editors, the one commit, and the recorded `GitRef`.
  - It works on a `lifecycle.WorktreeHost` (`Require`, `BranchExists`, `MergeRequest`, `OpenMergeRequest`, `Read`, `Commit`); `Read` fails with `lifecycle.ErrNotAFile` for a path that is not a file. `lifecycle.NewWorktree(host, state, lifecycle.WorktreeConfig)` builds it.
  - Hosts that guard each file, such as GitLab, add an optional `lifecycle.WorktreeStater`.
  - `branchname.go` names a new branch from a glob (`ErrInvalidBranch`); `CommitMessage` and `MergeRequestTitle(source, target)` are the texts every Git provider uses.
  - The CI asks it `RequireBranchCreated()`.
- **The manifest editors** (`manifest.go`, `manifest_gomod.go`, `manifest_maven.go`, `manifest_npm.go`) are `lifecycle.ManifestEditor` values: `NPMVersionEditor` (package.json), `MavenVersionEditor` (pom.xml), `GoVersionEditor`/`GoToolchainEditor` (go.mod). Each changes one version and leaves the rest of the file unchanged; they fail with `ErrNoManifestVersion` or `ErrInvalidManifest`.
- **`lifecycle.Runs[ID, T]`** (`runs.go`, `runs_start.go`) locates the run the expectations refer to, and is `expect`'s `Locator`. ID is `int64` for GitLab and GitHub, and the workflow name for Argo.
  - It covers `UsingWorkflow` (an empty glob selects every run), `Started`, `Expect`, `Require`/`Current`/`Known` and `GitRef`.
  - `lifecycle.NewRuns(recorder, …)` builds it from a `lifecycle.RunRecorder` (`Require`, `Record`, which pushes the run's undo), for an engine Git events never start; `lifecycle.NewRunsWithFinder(finder, …)` from a `lifecycle.RunFinder` (`Search`, `Find`, returning `[]lifecycle.RunCandidate[ID]`), for a Git engine. Both take a `lifecycle.RunsConfig`.
  - `Runs.One(names)` picks the one workflow a start could start, failing with `ErrNoWorkflowMatches` or `ErrAmbiguousWorkflow`.
  - The start rules:
    - `StartBranch(tree, defaultBranch)`: the recorded branch, else the default once no new branch is pending (`lifecycle.PendingBranch`, which `Worktree` is); without a branch it fails with `ErrNoStartBranch`.
    - `StartCommit()`, and `CheckHead` (`ErrCommitNotHead`).
- **`lifecycle.Undo`** (`undo.go`) holds what one scenario's provider must undo. A provider pushes an undo when it creates something: `Push` for what is always undone (a branch, a run), `PushMergeRequest` for a merge request. `Run(ctx, lifecycle.UndoOptions)` runs them last first, at most once each, joining their errors, and skips the merge requests unless `UndoOptions.MergeRequests`.
- **`expect.Expectations[ID]`** (`service/expect`; `expect.New(prefix, locator, src, opts...)`) implements every workflow and job expectation: status, duration, the jobs table, existence, logs, both forms of each negation, and `Workflow`/`NoWorkflowShouldBeTriggered`. An expectation that does not hold fails with `expect.ErrNotMet`.
  - It reads, by run ID, through an `expect.Source` that the provider implements (`Run`, `Jobs`, `Log`, `Match`), in the neutral `expect.Run`/`expect.Job` model, so providers differ only in how they read.
  - It waits with `watch.Await`; a negated expectation holds when the watch expires.
  - A provider declares what it lacks with `expect.WithoutStatuses`/`expect.WithoutStages`.
  - `AwaitArtifacts` serves the workflow artifact sentences.
  - `expect.Job.Key` carries a non-numeric ID (Argo's node IDs).
  - `UserTriggersJob` (`actions.go`) waits until the named jobs are WAITING, then hands them to the source if it is an `expect.JobTrigger`: GitLab plays them, GitHub approves them, Argo sets outputs and resumes. `expect.WithoutTriggerVariables` rejects variables at once (GitHub).

Errors carry their package's prefix: `service:`, `lifecycle:`, `expect:`, `runtime:`.

### Integration (`internal/integration`)

The root holds the language and binds it.

- **`grammar.go`** declares every method's sentence (`sentence*`, unexported) as an expression, such as `job {string} should take at most {duration}`, and the decoders (`decoders()`): `service.ReadVariables`, `ReadArtifacts` and `ReadJobRows`, each a `runtime.WithDecoder`. A `{status}` needs none: `service.Status` implements `UnmarshalText`.
  - `gitBindings` declare the three `GitEngine` sentences once, each with how it binds on a `GitEngine`; `bindToEngine` binds them from it, to `ErrNotGitEngine` on another engine, and `GitOnly` matches a step's text against them, for validate.
  - An action that can pass variables has two sentences, `sentence<X>` and `sentence<X>WithVariables`, bound to the same method: the first through `withoutVariables` (or a closure), which passes nil.
  - `versionIsStaged`/`versionInIsStaged` map each staging sentence to `VersionIsStaged` with its ecosystem.
- **`initializer.go`**: the `Initializer` gives each scenario:
  - a `runtime.State` (`runtime.NewState`), sealed except while a step runs;
  - a `runtime.Binder` with the decoders, the dynamic values' resolver and the State's step scope (`Open`/`Seal`);
  - one `builtin.Driver` from the `builtin.DriverFactory`, every sentence bound to it with one `sc.Step` line;
  - with the driver, an AfterScenario hook that calls `Driver.Cleanup` on a ctx cut from the scenario's cancellation, with `lifecycle.UndoOptions{MergeRequests: execution.post_execution_cleanup.enabled}`; a failure fails the scenario as `integration: cleanup: …`;
  - the plugins' sentences (`plugin.Registry`).

  A scenario that cannot be bound fails before its first step, with the cause. When the driver cannot be built, nothing is bound to it and no cleanup hook is registered.
- **`runtime`** is how a step runs (`binder.go`, `declaration.go`, `capture.go`, `decoder.go`, `godog.go`, `format.go`; dynamic values in `resolver.go`, `dynamic.go`, `data.go`, `run_context.go`; `state.go`). It is generic: what is service-specific is injected.
  - `Declaration` (`Parse`, `Declare(expression)`) builds the anchored regular expression from the expression's words, with one capture group per parameter (`capture.go`: the pattern, where a dynamic value may be, and the converter of each parameter type). `{docstring}` and `{table}` capture nothing: they stand for the step's colon. `Declare` fails on a parameter type with no capture.
  - `Binder` (`NewBinder(resolver, opts...)`, `Bind`/`MustBind`, `StepFunc`) gives godog a step function that takes only strings and the block (`godog.go` converts a godog table or doc string to `step.Table`/`step.DocString`), fills each value through the `Resolver`, decodes it (`WithDecoder`) or converts it (`step.Convert`) to the function's parameter, and calls it inside the step scope (`WithStepScope`).
  - A value that does not convert or decode fails the step as `{placeholder}: …` before the function runs. A parameter takes a value of its own type, of the same basic kind (an `int64` to an `int`), or, from a string, a type that unmarshals text (`step.Glob`, `service.Status`). A defined type other than the value's, such as a named string, needs a decoder or `UnmarshalText`; `Bind` refuses one with neither.
  - `Format` writes a value back as a step would write it, so it converts back to the same value; templates see shared values written this way.
  - Dynamic values: `NewResolver(source, rc)` returns the `Resolver`: `text/template` with `missingkey=error`, the parse tree checked for logic and functions outside the allowed set, parsed templates cached. `RunContext` (`NewRunContext(cfg)`, provided by the graph) is what every scenario of a run reads alike: the parameters, `Configuration.Public()`, the repository and the engine. The template data comes from the State's public reads; a namespace not produced yet is absent, so using it fails, naming it.
  - `State` (`NewState()`) is the scenario's State, the one implementation of the roles and of `step.Values`: values normalised and cloned in and out (`step.Normalize`/`step.Assign`; keys must be identifiers, `step.ErrKey`). A value set as a named string or int is kept as a `string` or `int64`, so `Get` gives it back to a named type only through `UnmarshalText`. A write while no step runs fails with `runtime.ErrSealed`.
  - It shadows the standard library's package; alias one of them in a file that needs both.
- **`builtin`** holds the built-in providers, compiled in and run in process.
  - `NewFxOptions` provides one `newDriverFactory(cfg, hc)`. It has one switch on the repository kind, which builds that Git host's client on the graph's `*http.Client`, and one on the engine kind; it fails with `builtin.ErrNoRepository` when no repository is configured, and on an unknown repository or engine kind, naming it (`builtin: repository: unknown kind "…"`, `builtin: engine "…": unknown kind "…"`); no kind falls back to another. No client is in the graph.
  - `driver.go` defines `Driver`: a `service.Repository`, a `service.Engine` and `Cleanup(ctx, lifecycle.UndoOptions)`, in one value. Each scenario's driver is:
    - the provider's `CI` for `$ref: repository`, or when no engine is selected;
    - otherwise, the provider's `Repository` paired with Argo (`simpleDriverImplementation`, not a `GitEngine`), whose `Cleanup` undoes the engine's runs, then the repository's. The Argo client is built once per run; each scenario gets its own engine.
- **Git providers** (`builtin/gitlab`, `builtin/github`):
  - `Repository` (`NewRepository(client, state)`, `repository_*.go`) is a `lifecycle.Worktree` over the provider's `host`, with the client and a private `State`, which holds the project (`requireProject()`) and the `lifecycle.Undo`. `Cleanup(ctx, opts)` runs that stack.
  - `CI` (`NewCI(client, state)`, `engine_*.go`) is the `service.GitEngine`. It embeds `*Repository`, `expect.Expectations[int64]` and `*lifecycle.Runs[int64, search]`, read through its `source` and `finder`, so it shares the repository and its cleanup by construction.
  - GitLab holds client-go's `*gl.Client`; GitHub holds go-github's `*gh.Client` (`github.com/google/go-github/v93`).
  - The undos: delete the new branch, close the merge (pull) request, cancel a pipeline or run that has not finished.
- **Argo** (`builtin/argo`) is an engine only (`NewEngine(client, state, refParameter, workflows)`). `workflows` is the UI's URL of the namespace's workflows (`<url>/workflows/<namespace>/`), which a workflow's URL extends.
  - It submits a WorkflowTemplate with the recorded branch or commit SHA in `refParameter`.
  - It reaches the Argo Server's REST API through its own `argo.Client` (`HTTPClient`), because the Go SDK would pull in Kubernetes.
  - Steps are the nodes that run (pods, suspends, retries). A suspend with no duration is a MANUAL step.
  - Logs come from the step's pod, named as Argo names it (`podname.go`).
  - `Cleanup` stops the workflows it submitted that have not finished (`Client.Stop`).
- **`plugin`** is Hecate's side of the extensions, which run over HashiCorp go-plugin against `plugin-sdk` (see below).

### Extensions and plugins

An external extension is configured the way Terraform configures a provider. The plugin's side is the `plugin-sdk` module; Hecate's side is `cli/internal/integration/plugin`.

- **`plugin-sdk/extension`** is what a plugin's `main` and its operations use (`extension.go`, `values.go`, `options.go`, `server.go`, `service.go`, `diagnostics.go`, `http.go`).
  - A plugin's `main` calls `extension.Serve(ctx, …)` with its `extension.Factory` and one `WithService` per service. `NewGRPCPlugin` serves in process, for tests.
  - Every operation has one signature, `extension.Operation`: a `Request` in, a `Response` out.
  - A `Capability` declares a sentence (`Expression: expression.MustParse("…")`) and names its operation by its full gRPC path, so Hecate invokes that path and gRPC routes it.
  - `WithService` serves a Go type's operation methods by reflection. An operation is `func(ctx, Request) (Response, error)`, optionally with the sentence's values as parameters after the `Request`, converted by `step.Convert` (a text becomes a `Glob` or a `*regexp.Regexp` through the `TextUnmarshaler` rule). A parameter of a defined type takes a value of another type only from a string, and only when it or its pointer implements `encoding.TextUnmarshaler`; a basic type takes one of the same kind (`int64` to `int`). `Capabilities` refuses a sentence whose operation's parameters can't take its values (`expression.Accepts`).
  - `Request.Input` carries the scenario's values as `*extension.Values` (a snapshot), the `GitRef` and the `Workflow`. An operation's `Set`/`Unset` on them, then its `Response.Changes`, travel back in order as changes; there is no other way to change Hecate's values.
  - `SettingError` names a setting the Factory rejects; `HTTPClient` is an HTTP client that propagates the trace.
  - It re-exports the step types a plugin needs (`Glob`, `Table`, `DocString`, `Date`, `Size`).
- **`plugin-sdk/step`** is what a step works with: the value types (`Table` with `Read`, `DocString`, `Glob` with `ParseGlob`/`Match`, `Date`, `Size`), `Convert`/`Value`, and the run so far (`GitRef`, `Workflow`, `MergeRequest`, `Event*`, the `Values` interface with `Assign`/`Normalize`, `ErrNoValue`, `ErrKey`).
- **`plugin-sdk/step/expression`** is how a sentence is written: `Parse`/`MustParse`, `Expression{Text, Words, Parameters, Block}`, the parameter types and the Go type each delivers (`Names`, `GoType`), and `Accepts`. Hecate and the plugins read sentences with the same lexer; cli builds its regular expressions from the `Words`, and a cli test checks every `expression.Names()` entry against its capture.
- **`plugin-sdk/protocol`** is what Hecate and a plugin agree on: `Handshake` (protocol version 2), `Kind`, `Propagator`, the generated `extensionpb`, and the host's half of the codec (`EncodeRequest`, `DecodeResponse`).
  - Arguments travel as the typed `Argument` message (a `oneof` per parameter type, `google.protobuf.Duration`/`Timestamp`, `Table` as header plus rows, `DocString` with its media type, any `encoding.TextMarshaler` as text); `Request.Arguments` holds them decoded, a list as `[]any`.
- **`plugin-sdk/internal/wire`** is the model of an operation call (`Request`, `Response`, `Values`, changes) and the full codec, which `extension` and `protocol` both serve; each mapping is round-trip tested there. **`plugin-sdk/internal/relay`** is the plugin side of the trace relay.
- **`plugin-sdk/pkg/watch`** waits: `Until(ctx, probe)` polls every 5s until the probe is done or fails, or the ctx deadline passes (`ErrExpired`); a ctx with no deadline is refused. `Await`/`Check`/`NotYet` build on it.
- **`plugin-sdk/api/`** holds the protobuf contracts: one buf module (`buf.yaml`, STANDARD lint), laid out by package (`api/hecate/extension/v1`). The code is generated where each `go_package` says (`protocol/extensionpb`).
- **`internal/integration/plugin`** is Hecate's side, and owns the client. `GrpcBasedExtensionFactory.New` starts the binary, with none of Hecate's environment, shakes hands with `protocol.Handshake`, then calls its `Configure` RPC (which calls the plugin's Factory). It returns an `Extension` whose `Execute` invokes `Request.Method`.
- **`GrpcRegistry`** (`registry.go`) is the `plugin.Registry`, built from the declared `plugins`:
  - It resolves each plugin's file when the graph is built.
  - On fx start, it starts every plugin in name order and reads its sentences (`Capabilities`). Each expression becomes a `runtime.Declaration`. A sentence claimed twice, a parameter type Hecate cannot capture or a plugin that doesn't start fails the start, after closing the plugins already started. On fx stop, it closes them.
  - `BindTo` binds each sentence in every scenario with the scenario's `runtime.Binder` (`StepFunc`): it fills and converts each value and calls `Execute` with the operation, those values and the State's snapshot. It applies the response's changes to the State, in order, before the step ends; then the response's `Error` fails the step.
- **Plugin traces are relayed through Hecate:**
  - When Hecate records traces, its telemetry provides a `telemetry.Relay`. Before `Configure`, the client serves the OTLP `TraceService` on a go-plugin broker ID (`trace_relay.go`) and sends that ID in `ConfigureRequest.trace_broker_id` (0 means traces are off).
  - On the plugin side, `Configure` dials that ID and installs the relay (`internal/relay`). Its exporter sends each span as it ends, with no retries, because go-plugin closes the broker before the plugin exits.
  - Hecate converts the received OTLP spans and hands them to its own batch processor, so they are exported, flushed and formatted together with its own spans, on the console too.
  - Neither side traces go-plugin's own services.

## CI

`.github/workflows/ci.yaml` filters the changed paths and calls:
- `plugin-sdk.yaml`: lint with a tidy check, test with coverage, proto drift (`make proto`, then no diff), and a check that no package outside the mock packages links testify or godog;
- `cli.yaml`: lint with a tidy check; tests on Ubuntu and macOS; static binaries for macOS and Linux on amd64 and arm64, cross-compiled on Ubuntu, each checked to link no testify; a smoke run of each binary on its platform (Ubuntu, Ubuntu arm, macOS on Apple silicon and Intel, Amazon Linux 2023 on both architectures: `version`, then `validate` of the integration tests' book); a CycloneDX SBOM per binary. The integration tests run on Ubuntu only. macOS binaries are not signed yet;
- `integration-test.yaml`: builds the CLI, then runs the integration tests.

A change to `plugin-sdk/` runs all three; a change to `cli/` runs `cli.yaml` and the integration tests; a change to `integration-test/` runs only the integration tests. Every job is one Make target, so a failure reproduces with `make <component>/<target>`.
