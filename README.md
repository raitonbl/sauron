# Hecate

Hecate is a CLI that tests CI/CD workflows (GitHub, GitLab, Argo Workflows) with scenarios written in a closed Gherkin vocabulary. The product specification is the claude.ai doc "Hecate: product specification" (https://claude.ai/artifact/UENjj4ZPWKSWyMqBXUKQyJ).

**Status:** the engine is a skeleton that answers "not implemented". The GitLab and GitHub providers implement every repository and engine sentence, and the Argo Workflows provider implements every engine sentence, but none of them is wired into the engine yet.

The rules the code follows are in [CONSTITUTION.md](CONSTITUTION.md).

## Repository layout

A monorepo of two independent Go 1.27 modules. There is no `go.work`: it is git-ignored, so create one locally if your IDE needs it.

- `cli/` (`github.com/delfimarime/hecate/cli`) is the binary (see [Architecture](#architecture)).
- `integration-test/` (`github.com/delfimarime/hecate/integration-test`) runs the built binary against its fixtures:
  - `testdata/book/<name>/` holds books;
  - `testdata/singleton/` holds single feature files such as `broken.feature`.

  It will run against the public GitHub service; that setup is still to do.

## Commands

Run them from the repo root; the root `Makefile` delegates to `<component>/Makefile`.

```sh
make cli/build              # bin/hecate with ldflags (package.json version + VERSION_SUFFIX, git hash)
make cli/test               # go test -race ./...
make cli/cover              # coverage profile + total (mock_based_* files are left out)
make cli/lint               # golangci-lint 2.14.0
make cli/sbom               # CycloneDX SBOM of the Linux binary in cli/sbom/ (trivy 0.76.2)
make cli/proto              # buf lint + generate the plugin gRPC code from cli/api/ (buf 1.50.0, via go run)
make integration-test/test  # needs make cli/build first, or HECATE_BINARY=<path>
```

To run a single test: `cd cli && go test -race -run 'TestUseCaseExecute$' ./internal/usecase/run/`.

## Using Hecate

### Units of test

A path given to a command is either a **book** or a **feature file**.

- **A book** is a directory.
  - Its feature files at the root, and those directly inside each immediate subdirectory, form one unit; deeper directories are ignored.
  - A book passes or fails as a whole.
  - Its logs go to `<dir>/<book>/[<subdir>/]<feature>/<scenario>.log`.
- **A feature file** given directly is a unit on its own, logged to `<dir>/<feature>/<scenario>.log`.

### Configuration

**Sources**
- `--config` names a file, and `--set key=value` overrides single keys.
- Environment variables use the `HECATE_` prefix: the binary's name in upper case.
- The configuration is always decoded, so a bad `--config` fails every command.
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

- `file` is required. It must exist and be executable, or every command fails, naming the plugin.
- viper lowercases map keys, so plugin names and setting keys reach the plugin in lower case (`authToken` arrives as `authtoken`).
- `--set plugins.<name>.settings.<key>=<value>` works; the environment cannot declare plugins or settings.

### The language

**Engines and timing**
- A scenario never names its engine or repository: the configuration does.
- There is no `within`. How long a workflow or a job may take is the scenario's to say (`should take at most`).
- `execution.scenario_timeout` bounds each scenario. A scenario that runs out of time still cleans up.

**Variables:** starting a workflow on the branch or the commit, and `a user triggers job`, each have a second sentence ending in `with the variables:` and a `| name | value |` table. GitHub dispatches them as inputs, GitLab as pipeline or job variables, Argo as the template's parameters or a suspended step's outputs. A push, a merge request and a start on the merge request take none.

**Dynamic values:** any value of a sentence, a table cell or a docstring may hold a Go template, filled when the step runs, before its value is converted.
- In a quoted value (`the project "{{ .Parameters.project }}"`) or bare where the placeholder is unquoted (`at most {{ .Parameters.limit }}`), except `{status}`, `{bool}` and an enum.
- The namespaces:
  - `.Parameters` (the run's parameters);
  - `.Configuration`/`.Config` (repository, engines and execution, with no credentials);
  - `.Repository` and `.Engine` (`Kind`, `URL`; the engine's `Name`, and `Namespace` for Argo);
  - `.Git` (`Branch`, `Commit.SHA`/`ShortSHA`, `Event`, `At`), `.MergeRequest` (`ID`, `URL`) and `.Workflow` (`ID`, `URL`), once a step has produced them;
  - `.Values`/`.Execution.Values`, the scenario's shared values.
- No logic: only fields and the functions `trunc`, `lower`, `upper`, `replace`, `trimPrefix`, `trimSuffix`, `regexQuote` and `printf`. A missing value fails the step, naming it; there is no default. A literal `{{` is written `{{"{{"}}`.

**Git-only sentences:** `the workflow is started on the merge request` and `a workflow should (not) be triggered` need the repository's own CI as the engine (`$ref: repository`). With another engine they fail and say so.

**What each provider does not support** (the specification's Service support tab):
- GitHub: no stage, no job artifacts, no start on a pull request, approvals without parameters.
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

## Architecture

All paths below are under `cli/`.

### Entry point and wiring

- **`cmd/main.go`** holds `AppName`, `AppVersion` and `AppHash`, set with `-ldflags`. `AppName` also sets the environment prefix.
- **`internal/app`** is the application's core: what every invocation shares, whatever runs on it.
  - **The base graph** (`app.newFxOptions`): the `config.BuildInfo`, `afero.Fs` (`afero.NewOsFs`), the configuration, telemetry and the `*http.Client`. The client starts plain, with no timeout of its own (the request's ctx bounds it), and every member of the graph's `http.client` group, a `func(*http.Client)`, configures it.
  - **The lifecycle:** `app.Execute[T]` and `app.Invoke[T, R]` take the build, a function and extra `fx.Option`s. They create the fx application of the base graph and those options, start it, call the function with the use case `T` (returning its response `R` for `Invoke`), and stop it, even on failure. A constructor that fails is reported by its own error (`dig.RootCause`).
  - **The root span:** the root command's `PersistentPreRun` records the command path (`app.WithCommand`), and `Invoke` opens the root span with it, on the graph's `trace.TracerProvider` (a no-op when the graph has none).
- **`internal/app/config`** loads `Configuration`.
  - Its sources are `config.Option`s: `WithFile`, `WithOverrides`, `WithEngine`. `config.WithSources(opts...)` supplies them to the graph as an `fx.Option`; without it, only the defaults and the environment are read.
  - `Configuration.validate` checks the shape on load.
  - `Configuration.Engine()` returns the selected engine (`EngineName`).
- **What a command adds:** the configuration's sources, the engine (`engine.NewFxOptions`) and its use case, passed as extra options to `app.Execute`. fx builds everything else, and only what the use case needs.
- **`internal/app/telemetry`**:
  - provides the `*zap.Logger` (ECS encoder, `go.elastic.co/ecszap`), which is also fx's event logger, logging fx events at debug;
  - provides the `*telemetry.Tracer`: the OpenTelemetry `trace.TracerProvider` (also provided on its own) and its span processor. The provider is built with the graph; its exporter is created when the application starts, with the start's ctx, and flushed when it stops. With traces off it is a no-op. It is injected, never installed as OpenTelemetry's global;
  - provides the `tracing.Relay` of the plugins' spans, which feeds the tracer's processor (nil with traces off);
  - joins the `http.client` group with a `func(*http.Client)` that wraps the client's transport: each request records a span of the tracer and is logged, inside that span;
  - offers `telemetry.WithTrace(ctx, logger)`, which adds `trace.id`/`span.id` to a log line.

### Commands and use cases

- **`internal/cmd`:** each command is a handler (`run`, `validate`) that calls `app.Execute` with a sub-function (`runWith`, `validateWith`), the engine and its use case. The sub-function prints the use case's result.
- **`internal/usecase`:** each use case is in `internal/usecase/<name>`, with its `Request`/`Result` and a `NewUseCase`.
  - The run use case hands its request to the orchestrator.
  - The validate use case parses through `language`, with the same `orchestrator.Discovery`.

### Engine (`internal/engine`)

`engine.NewFxOptions` composes the orchestrator and the executor.

- **`orchestrator`** decides how paths run.
  - A `Discovery` (`NewDiscovery(fs)`) resolves paths into units (`orchestrator.Unit`).
  - `Run` parses every feature before anything runs, writes the scenario logs, and hands each unit to the executor as one execution.
- **`executor`** runs a collection of `language.Feature`s as one Gherkin execution on `cucumber/godog`.
  - It handles the execution's hooks (before/after scenario and step), logs and concurrency, and knows nothing of books.
  - It sets each scenario's deadline when the scenario starts, and lifts it for the AfterScenario hooks.
  - With no vocabulary wired yet, every scenario errors with `executor.ErrNotImplemented`.
- **`language`** is the Gherkin model only: it parses `.feature`/`.gherkin` files with `cucumber/gherkin`.
  - A `language.Feature` is a file's contents and its pickles.
  - A `language.Scenario` is a `*messages.Pickle` plus its `Source` (book and path).

### Contracts (`pkg/workflow`)

One file per role:

- **`Repository`** (`repository.go`) is the one Git host:
  - the project and the branch in context (created lazily);
  - the merge request and staged changes;
  - the Git events: `When a commit is pushed`, `When a merge request is opened into`.
- **`Engine`** (`engine.go`) runs workflows: `using workflow`, the starts on a branch or a commit, job triggers, and every expectation. `Not()` returns `NegatedEngine`.
- **`GitEngine`** embeds `Engine` for the repository's own CI. It adds `started on the merge request`, `a workflow should be triggered`, and `NotGit()` for `NegatedGitEngine` (Go cannot narrow `Not()`'s result). Argo Workflows is a plain `Engine`.
- **`RepositoryFactory`/`EngineFactory`** build each contract per scenario, for external providers.
- **The scenario's State** (`pkg/plugin/state.go`) is what a scenario's repository, engine and plugins share, seen through narrow roles:
  - `Values` (`Get`/`Set`/`Unset`/`Snapshot`): flat values keyed by identifiers (`plugin.ValidKey`), of the placeholder types, last writer wins;
  - `RepositoryState` adds `WithGitRef`: the repository records a `GitRef` (branch, commit, `MergeRequest{ID, URL}`, last Git event and its time);
  - `EngineState` adds `WithWorkflow`/`Workflow` (`Workflow{ID, URL}`, recorded by `runs.Tracker` when a run starts or is found) and reads the `GitRef`;
  - `CIState` is both, for the repository's own CI.
  - Its one implementation is `internal/integration/state`; the kit's tests use the `MockBased{Values,RepositoryState,EngineState}` mocks.
- **`tables.go`/`status.go`** hold the tables and the status model. `ReadVariables`/`ReadArtifacts` read the sentence tables for every provider.

### Integration (`internal/integration`)

The root holds the language and binds it.

- **`grammar.go`** declares every method's sentence (`Sentence*`) in the placeholder notation, such as `job {string} should take at most {duration}`. `helper.go` binds each with `sc.Step(b.Bind(SentenceX, method))`, on the scenario's `notation.Binder`: `pkg/kit/notation` gives the regular expression and a step function that converts each value to the method's parameter (`time.Duration`, `int`, a named string type…). An action that can pass variables has two sentences, each bound to its own method:
  - `Sentence<X>`, bound to `<X>`;
  - `Sentence<X>WithVariables`, bound to `<X>WithVariables`, which takes the table.
- **`helper.go`**: the `Initializer` gives each scenario:
  - a `state.State`, sealed except while a step runs;
  - a `notation.Binder` with the dynamic values' resolver and the State's step scope (`Open`/`Seal`);
  - one `builtin.Driver` from the `builtin.DriverFactory`, bound to every sentence;
  - the plugins' expressions (`plugin.Registry`).

  A scenario that cannot be bound fails before its first step, with the cause. With an engine that is not a `GitEngine`, the Git-only sentences fail with `integration.ErrNotGitEngine`.
- **`state`** is the scenario's State: values cloned in and out, a write while no step runs fails with `plugin.ErrStateSealed`. `RunContext` (`NewRunContext(cfg)`, provided by the graph) is what every scenario of a run reads alike: the parameters, the credential-free configuration view, the repository and the engine. `Data(rc)` gives the templates their namespaces; one not produced yet is absent, so using it fails, naming it.
- **`dynamic`** is the resolver: `text/template` with `missingkey=error`, the parse tree checked for logic and functions outside the allowed set, parsed templates cached.
- **`builtin`** holds the built-in providers, compiled in and run in process.
  - `NewFxOptions` provides the Git hosts' clients. Each constructor runs, but only the one `repository.kind` names builds its client, on the graph's `*http.Client`; the other is nil.
  - `driver.go` defines `Driver`: a `workflow.Repository` and a `workflow.Engine` in one value. `newDriverFactory` builds each scenario's driver:
    - the provider's `CI` for `$ref: repository`, or when no engine is selected;
    - otherwise, the provider's `Repository` paired with Argo (`simpleDriverImplementation`, not a `GitEngine`). The Argo client is built once per run; each scenario gets its own engine.
  - It fails with `builtin.ErrNoRepository` when no repository is configured.
- **Git providers** (`builtin/gitlab`, `builtin/github`):
  - `Repository` (`NewRepository(client, state)`, `repository_*.go`) is a `worktree.Worktree` over the provider's `host`, with the client, the `plugin.RepositoryState` and a private `State`.
  - `CI` (`NewCI(client, state)`, `engine_*.go`) is the `workflow.GitEngine`. It embeds `*Repository` and `runs.Core`, read through its `source` and `finder`, so it shares the repository by construction.
  - GitLab holds client-go's `*gl.Client`; GitHub holds go-github's `*gh.Client` (`github.com/google/go-github/v93`).
- **Argo** (`builtin/argo`) is an engine only (`NewEngine(client, state, refParameter, workflows)`). `workflows` is the UI's URL of the namespace's workflows (`<url>/workflows/<namespace>/`), which a workflow's URL extends.
  - It submits a WorkflowTemplate with the recorded branch or commit SHA in `refParameter`.
  - It reaches the Argo Server's REST API through its own `argo.Client` (`HTTPClient`), because the Go SDK would pull in Kubernetes.
  - Steps are the nodes that run (pods, suspends, retries). A suspend with no duration is a MANUAL step.
  - Logs come from the step's pod, named as Argo names it (`podname.go`).
- **`plugin`** is Hecate's side of the external providers and extensions, which run over HashiCorp go-plugin against `pkg/`.

### Provider kit (`pkg/kit`)

Helpers for any provider, built-in or plugin, so they stay public.

- **Small helpers**
  - `table.Read` reads a sentence table by its header.
  - `pattern` checks and matches the language's globs, and names branches from them.
  - `notation` reads a sentence declaration (`Parse`): the anchored regular expression, one capture group per placeholder, and each placeholder's `Type`, which converts the captured text to its Go value (`string`, `int64`, `float64`, `bool`, `time.Duration`, `time.Time`, `Date`, `Size`, a slice, or a `Table`/`DocString` for the block). `{docstring}` and `{table}` capture nothing: they end the declaration and stand for the step's colon. A `Binder` (`NewBinder(resolver, WithStepScope(begin, end))`) gives godog a step function that takes only what godog itself passes (strings and the block), fills each value's templates through the resolver (quoted values after unescaping, table cells and docstrings too) and converts it for the function bound, inside the step scope; a value that doesn't convert (a `{regexp}` that doesn't compile, a `{url}` that isn't absolute) fails the step. A parameter takes a value of its own type or of the same kind (an `int64` to an `int`, a `string` to a named string type); a `*godog.Table`/`*godog.DocString` parameter receives godog's block as is.
  - `watch.Until` polls until a condition holds or the ctx deadline passes.
  - `tracing` sets up OpenTelemetry:
    - **Hecate's side, injected:** the provider (`NewProvider`), the batch processor over the `OTEL_*` exporter (`NewProcessor`), the `Relay` that feeds it (`NewRelay`), and instrumentation on a given provider (`HTTPTransport`, `GRPCClientHandler`).
    - **A plugin's side, global** (a plugin process has no graph): `Relayed`, `Propagate`, `HTTPClient` and `GRPCServerHandler`.
- **`expect.Expectations`** implements every workflow and job expectation: status, duration, the jobs table, existence, logs, negation.
  - It works on an `expect.Source` that the provider implements (`Require`, `Run`, `Jobs`, `Log`, `Match`), in the neutral `expect.Run`/`expect.Job` model, so providers differ only in how they read.
  - A provider declares what it lacks with `expect.WithoutStatuses`/`expect.WithoutStages`.
  - `AwaitArtifacts`/`ArtifactNames` serve the workflow artifact sentences.
  - `expect.Job.Key` carries a non-numeric ID (Argo's node IDs).
  - `UserTriggersJob` waits until the named jobs are WAITING, then hands them to the source if it is an `expect.Trigger`: GitLab plays them, GitHub approves them, Argo sets outputs and resumes. `expect.WithoutTriggerParameters` rejects parameters immediately (GitHub).
- **`runs.Tracker[ID, T]`** follows the run that the expectations refer to. ID is `int64` for GitLab and GitHub, and the workflow name for Argo.
  - It covers `using workflow`/`Selects`, `Started`, `Expect`, `Require`/`Current`/`Known`, and `a workflow should be triggered`.
  - It is given either a `runs.Recorder` (`Require`, `Record` for cleanup) or, for a Git engine, a `runs.Finder` (`Trigger`, `Find`). Without a Finder, Git events start no run.
  - `Tracker.One(names)` picks the one workflow a start could start, failing with `ErrNoWorkflowMatches` or `ErrAmbiguousWorkflow`.
  - The start rules:
    - `StartBranch(tree, defaultBranch)`: the recorded branch, else the default once no new branch is pending; without a branch it fails with `ErrNoBranch`.
    - `StartCommit()`, and `CheckHead` (`ErrCommitNotHead`).
  - `runs.Core[ID, T]` bundles the expectations and the tracker, so `Not`/`NotGit` negate both (`Core.Negated`, `IsNegated`).
- **`worktree.Worktree`** implements every repository sentence except `Project`: the branch in context (lazy), the merge request, staging and the ecosystem editors, the one commit, and the recorded `GitRef`.
  - It works on a `worktree.Host` (`Require`, `BranchExists`, `MergeRequest`, `OpenMergeRequest`, `Read`, `Commit`).
  - Hosts that guard each file, such as GitLab, add an optional `worktree.Stater`.
  - The CI asks it `RequireBranchCreated()`.
- **`ecosystem`** holds the manifest editors (`ecosystem.Editor`): `NPMVersion` (package.json), `MavenVersion` (pom.xml), `GoVersion`/`GoToolchain` (go.mod). Each changes one version and leaves the rest of the file unchanged.

### Extensions and plugins

An external extension is configured the way Terraform configures a provider.

- **`pkg/extension`** holds what the plugin side uses: the contract, `Serve` with `WithService` and its glue `extension.GRPCPlugin`, the request/response codec, and the generated `extensionpb`.
  - A plugin's `main` calls `extension.Serve(ctx, …)` with its `extension.Factory` and one `WithService` per service.
  - Every operation has one signature, `extension.Operation`: an `OperationRequest` in, an `OperationResponse` out.
  - An `Expression` names an operation by its full gRPC path, so Hecate invokes that path and gRPC routes it.
  - `WithService` serves a Go type's operation methods by reflection. An operation is `func(ctx, Request) (Response, error)`, optionally with the sentence's values as parameters after the `Request`, converted by `notation.Convert`. `Capabilities` refuses a sentence whose operation's parameters can't take its values.
  - `Request.Input` carries the scenario's values as `*extension.Values` (a snapshot), the `GitRef` and the `Workflow`. An operation's `Set`/`Unset` on them, then its `Response.Changes`, travel back in order as `ValueChange`s; there is no other way to change Hecate's values. The protocol version is 2.
  - Arguments travel as the typed `Argument` message (a `oneof` per placeholder type, `google.protobuf.Duration`/`Timestamp`, `Table` as header plus rows, `DocString` with its media type); `Request.Arguments` holds them decoded, a list as `[]any`.
- **`internal/integration/plugin`** is Hecate's side. `GrpcBasedExtensionFactory.New` starts the binary, with none of Hecate's environment, then calls its `Configure` RPC (which calls the plugin's Factory). It returns an `Extension` whose `Execute` invokes `Request.Method`.
- **`GrpcRegistry`** (`registry.go`) is the `plugin.Registry`, built from the declared `plugins`:
  - It resolves each plugin's file when the graph is built.
  - On fx start, it starts every plugin in name order and reads its sentences (`Capabilities`). Each declaration is parsed by `notation`. A sentence claimed twice, a declaration that doesn't parse or a plugin that doesn't start fails the start, after closing the plugins already started. On fx stop, it closes them.
  - `BindTo` binds each sentence in every scenario. Its step function has the declaration's `StepType` (built with `reflect.MakeFunc`, since godog has no variadic steps); it converts each value to its placeholder's type (`Declaration.Values`) and calls `Execute` with the operation, those values and the State's snapshot. It applies the response's changes to the State, in order, before the step ends; then the response's `Error` fails the step.
- **Plugin traces are relayed through Hecate:**
  - When Hecate records traces, its telemetry provides a `tracing.Relay`. Before `Configure`, the client serves the OTLP `TraceService` on a go-plugin broker ID (`trace_relay.go`) and sends that ID in `ConfigureRequest.trace_broker_id` (0 means traces are off).
  - On the plugin side, `Configure` dials that ID and installs `tracing.Relayed`. Its exporter sends each span as it ends, with no retries, because go-plugin closes the broker before the plugin exits.
  - Hecate converts the received OTLP spans and hands them to its own batch processor, so they are exported, flushed and formatted together with its own spans, on the console too.
  - Neither side traces go-plugin's own services (`tracing.GRPCServerHandler`/`GRPCClientHandler`).
- **`api/`** holds the protobuf contracts: one buf module (`buf.yaml`, STANDARD lint), laid out by package (`api/hecate/extension/v1`). The code is generated where each `go_package` says (`pkg/extension/extensionpb`).

## CI

`.github/workflows/ci.yaml` filters the changed paths and calls:
- `cli.yaml`: lint, tidy check, test, build, then a CycloneDX SBOM of the binary;
- `integration-test.yaml`: builds the CLI, then runs the integration tests.

A change to `cli/` also runs the integration tests.
