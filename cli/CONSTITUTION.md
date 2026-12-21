# CLI constitution

The rules of the `cli` module, by the pillars of the root [CONSTITUTION](../CONSTITUTION.md). What the code does and how it is laid out is in [README.md](README.md).

## I. Security

### Mandatory

- **One mask per command:** the base graph provides it, every output masks with it and `cmd`'s `execute` masks the error it returns with the same instance; no other code outside the tests calls `config.NewSecretMask` (`execute` builds one only when an option failed and the graph built nothing), since a second instance would miss the secrets added to the first (forbidigo `config.NewSecretMask`).
- **`newMaskedPublish` is the run's one masking stage,** and nothing else masks an event (`TestNewMaskedPublishMasks`).
- **What a plugin says about itself and its settings leave `integration/plugin` only as `service.PluginService`:** a sensitive setting is listed by key with no value, whatever the consumer (`TestServerGraphNoSecretReachesTheAPI`; review).
- **A sensitive value never leaves through a result:** `usecase.NewSettingEntry` is the only way a configuration entry or a plugin setting is built, and it drops the value of a sensitive one (`TestServerGraphNoSecretReachesTheAPI`; review).
- **File values are decoded strictly; only text is parsed.** The file's `spec` is decoded with no weak typing (`checkSpec`), so every value has the YAML/JSON type of its field; only environment and `--set` text goes through the weak decode that parses text to the field's type (review).
- **A tool's error leaves masked:** every MCP tool returns its error through the graph's one mask (`TestToolErrorsAreMasked`).
- **`os/exec`** is imported only by `builtin/process`, the plugin launcher (`plugin/launcher.go`), `pkg/browser` and `project/service/git`: every scenario's program starts through its `Runner`, and the host's `git` through `project/service/git` (depguard `exec`).

### Verification

`make cli/lint` runs depguard and forbidigo, in `cli.yaml`'s `lint` job; `make cli/test` runs the tests, in its `test` job (`make cover`). The rest is checked in review.

## III. Resource utilization

### Mandatory

- **One pool.** The process has one pond pool, the app pool (`appPondPool`, built by `newAppPondPool` in `internal/app`), unbounded and with no panic recovery, built once in the base graph; nothing but `newAppPondPool` calls `pond.NewPool` (forbidigo `pond.NewPool`).
- **Every other pool is a subpool of `appPondPool`,** added only when a kind of work needs a bound or a name of its own (review).
- **`scenarioPondPool` holds slots and nothing else,** so `config.MachineConcurrencyLimit()` bounds every running scenario of the process. A scenario runs only while it holds a slot of its execution's subpool; nothing else submits to `scenarioPondPool` or to a subpool of it, and pond is the only place slots are counted (review).
- **Work that must wait for its tasks always submits them through a group** (`pool.NewGroup()`) (review).
- **Each suite of a run is a task of its own, not of a group,** since a group starts no task once one failed (review).
- **`suitePondPool` is unbounded,** because a suite keeps its worker for as long as its scenarios run and must never wait for a worker or take a slot (review).
- **`appPondPool` itself runs every long-lived task of a graph** (review).
- **The deadlock rule:** a task never waits on a task of the same bounded pool or of a bounded pool above it (`scenarioPondPool`, a run's slots, `pluginPondPool`); waiters live on the unbounded `appPondPool` (review).
- **Only `appPondPool` has a stop hook,** and it is built first, so it stops last, within the graph's 15 s (`stopTimeout`); its stop waits for every task of the tree (`TestServerGraphStopsTheRunsBeforeThePools`, `TestInvokeBoundsTheStop` in `cmd`; review).
- **A subpool has no stop hook,** and nothing submits to a subpool once the graph is stopping (review).
- **An execution's graph receives the server's tree** (`app.WithPondPools`), so every limit is the process's, and builds and stops no pool (review).
- **No bare `go` in a graph:** any goroutine of a graph is a task of `appPondPool`. Three `go` statements remain, each for its reason: `escalate` (`cmd/signals.go`) runs before any graph exists and for the life of the process; `extensionClient.serveTraceRelay` (`internal/execution/integration/plugin/extension_client.go`) runs the plugin library's accept loop, which ends with the plugin's broker; `Server.start` (`internal/console/server/server.go`) runs the standard library's accept loop, which the server's stop waits for (review).
- **Locks are taken scheduler, then execution, then level 2's turn** (review; `go test -race`).
- **The scheduler runs each execution as one task of `appPondPool`,** which lives as long as the execution, with no bound on their number (review).

### Verification

`make cli/lint` runs forbidigo, in `cli.yaml`'s `lint` job; `make cli/test` runs the tests with the race detector, in its `test` job (`make cover`). The rest is checked in review.

## IV. Readability and maintainability

### Mandatory

- **An `fx.In` struct sits beside its consumer, anonymous unless a test or a second function names it;** a named, grouped or optional dependency always comes through an `fx.In` struct (review).
- **A function one type calls is its method, the functions its tests call too; a function about an argument of a type of its package is a method of that type, in the file that declares it** (review).
- **A free function never sits above or between a file's methods:** it goes below the last one (review).
- **A function that several files of a package share** lives in the file that declares what it is about, else in `helper.go` (`helper_<subject>.go` when a package's helpers have several subjects); its tests are in `helper_test.go` (review).
- **One cobra file per command, named so it reads as one:** `cmd_<command>.go`, or `cmd_<command>_<subcommand>.go` for a nested command (`cmd_root.go` for the root), with a builder named `New<Command>Cmd`; a command that reads the root's options is built by `New` with them, already resolved, and its builder is unexported (`newRunCmd(build, o)`) (review).
- **A flag type shared by commands lives in `flags_<name>.go`;** one that belongs to a single command sits at the bottom of that command's file (review).
- **A component a command displays lives in `cmd_<command>_<component>.go`** when one command shows it, and in the `internal/cmd/components` package once several do (review).
- **Every name of a use case carries its prefix:** its `<Name>Request` and `<Name>Result` (review).
- **In `rest`, a struct a route decodes is `<operation>Request` and a body `rest` builds is `<resource>Response`,** unexported and declared in `types.go` (review).
- **An operation that decodes nothing, or writes a `usecase` result as is, has no type of its own** (review).
- **A controller attaches its routes in `Bind`** (review).
- **A struct that is the body of an event carries the event's name and ends in `Event`;** a type that is never published does not (review).

### Recommended

- **One owner prefix per message,** added once, at the exported boundary. `service:`, `workspace:`, `runtime:` and `config:` prefix with their package; a provider or a tool prefixes with its own name (`gitlab:`, `archive:`); a building block (`lifecycle`, `expect`) prefixes with the provider's name it was built with, taken as a positional `prefix` first argument, and its sentinels carry none. A provider keeps its name in one `providerName` constant (review).
- **Two imports with one package name:** the standard library's package, or the package nearer the module root, keeps its name; the other takes its parent folder's name joined to its own: `pkgfs` for `pkg/fs` beside `io/fs`. A file that imports only one of them uses no alias (review).
- **A component's file is named `<name>_<role>.go`, and a file holding one concern of it `<name>_<role>_<context>.go`** (made-up examples: `widget_service.go`, `widget_service_open.go`). The role is what the component is: a service, a store, a scheduler, a client, a parser, a controller, a use case, a decorator, a publisher. An OS suffix comes last (`widget_store_linux.go`), and a test file keeps its source's name (`widget_service_open_test.go`). Types that only make sense together share a file (a component's state, its subscriber and its output). The rule applies to old files as to new ones (review).
- **A package that declares an exported interface keeps its public contracts in `types.go`:** the exported interfaces, the exported function types used as seams, and the exported types declared in that package that those interfaces take or return. Sentinel errors stay in `errors.go`, implementations in their `<name>_<role>.go` files, a data type that only implements an interface (each event struct implementing `model.Event`) in its own file, and a type with methods or a constructor stays with its behaviour. `console/server/rest`'s `types.go`, its unexported request and response types, keeps its role (review).
- **Contracts are shaped by behaviour, not by sentence** (`VersionIsStaged(ctx, eco, path, version)`, `WorkflowIsStartedOnBranch(ctx, variables)`) (review).
- **A provider is a component too:** `<provider>_<role>.go` is its entry file, and a provider that serves several roles splits by role, as `<provider>_repository_<context>.go` and `<provider>_engine_<context>.go` do for the `Repository` and the `CI` (review).

### Exceptions

- Against **A function one type calls is its method** (this file): a function stays free when a constructor, a closure (a `usecase.NewUseCase` function) or a package variable calls it, when it has type parameters, or when it builds a value (`new<Name>`, the `*Error` constructors).
- Against **A component's file is named `<name>_<role>.go`** (this file): `fx.go`, `doc.go`, `helper*.go`, `errors.go`, `types.go`, the `cmd_*` command files and the files that hold only model data (`rest`'s and `mcp`'s `types.go`) are not components and keep their own names.

### Verification

Review.

## V. Architecture and dependency management

### Mandatory

#### Modules (depguard)

- **The CLI is three modules, `execution`, `project` and `console`, on the core `internal/app`; `cmd` composes them.** Only `internal/cmd` imports a module's entry point (`internal/<module>`). `project` depends on `execution`, never the reverse, and reaches it only through `execution/service`'s contracts and `execution/model`; `console` reaches the other modules only through their services, models and use cases; neither imports `internal/cmd` (depguard `execution`, `project`, `console`).
- **A service never imports a use case;** the use cases are called by the adapters only, `cmd`, `console/server/rest` and `console/server/mcp` (depguard `servicesusecases`).

#### Layering (depguard)

- **viper** lives only in `internal/app/config`; no other package imports it (depguard `viper`).
- **afero** is imported by no package: it stays in the module only as viper's own dependency (depguard `afero`).
- **The application's core** (`internal/app/...`) never imports cobra, `internal/cmd` or a module (`internal/execution`, `internal/project`, `internal/console`) (depguard `app`). Only `internal/cmd` imports `internal/app` itself, and tests that build its base graph; everything else takes what it provides by injection (depguard `apprun`).
- **Use cases** (`internal/*/usecase/...`) never import cobra, pflag or `internal/cmd` (depguard `usecase`).
- **The HTTP server** (`internal/console/server/...`): `server` owns the gin engine and its middleware and imports gin, `github.com/gin-contrib/secure` (the headers and CSP), zap, fx, `internal/*/usecase` and its three sub-packages (depguard `server`); `server/rest` imports gin (with gin's validator), fx and `internal/*/usecase` only, and renders and binds JSON with `encoding/json/v2` and its own validator (depguard `serverrest`; forbidigo bans gin's own JSON and binding methods, its stock bindings, its global validator and its JSON renders); `server/ui` imports gin and the standard library only (depguard `serverui`); `server/mcp` imports the MCP SDK, fx, `internal/*/usecase` and the standard library only, never gin (depguard `servermcp`), and is the only package that imports the SDK (depguard `mcpsdk`). No sub-package imports `server` or another, and no other package imports gin or the validator (depguard `gin`, `serverrest`, `serverui`, `servermcp`).
- **The service layer** (`internal/execution/service/...`) never imports cobra, `internal/cmd`, `internal/*/usecase` or `internal/execution/integration` (depguard `servicelayer`). `service/discovery`, `service/runner` and `service/scheduler` export only their `NewFxOption`, and never import each other (depguard `servicediscovery`, `servicerunner`, `servicescheduler`); `service/scheduler` never imports godog (depguard `servicescheduler`); the contracts never import them (depguard `servicecontracts`). Only the execution module's entry point, `internal/execution/fx.go`, and the use cases' tests import them (depguard `serviceimplementations`), and only `service/scheduler` and that entry point import `service/store` (depguard `servicestore`).
- **A module's `model`** (`internal/<module>/model`) holds its shared data types and imports only `internal/app` and, for `project/model`, `execution/model`, never a service, use case, integration, `internal/cmd`, HTTP, cobra, pflag, fx or gin (depguard `models`).
- **`execution/service/runner/report`** writes the report from the run's events alone: outside its tests it imports only the standard library, yaml, `internal/execution/service`, `internal/execution/model`, `internal/app/config`, `cli/pkg/event` and `cli/pkg/fs` (depguard `runnerreport`). Only `execution/service/runner` imports it (review).
- **`cli/pkg`'s libraries import nothing of Sauron,** and any layer may import them (depguard, one rule each):

  | Library | What it is | It imports | Rule |
  |---|---|---|---|
  | `pkg/event` | the event bus | the standard library and `github.com/oklog/ulid/v2` | `pkgevent` |
  | `pkg/fs` | file helpers | the standard library | `pkgfs` |
  | `pkg/browser` | opens the system's browser | the standard library, `os/exec` included | `pkgbrowser` |
  | `pkg/procgroup` | the step programs' process groups, so the process can kill them before it ends | the standard library | `pkgprocgroup` |
- **Integration:** nothing under `internal/execution/integration` imports cobra, `internal/cmd` or `internal/*/usecase` (depguard `integration`), and only the integration root and `integration/plugin`'s `registry_list.go` and `fx.go` import `internal/execution/service` (depguard `integrationcontracts`).
- **godog** may be imported only by the service contracts (the scenario initializer and its mock), `execution/service/runner`, the integration root (step registration), `execution/integration/runtime` and `execution/integration/plugin` (depguard `godog`).
- **`execution/integration/service/**`** (the contracts and their building blocks, `lifecycle`, `expect` and `workspace`) never imports the integration root, `builtin`, `plugin` or `runtime`: a service sees shared values only through the roles declared in `service` (depguard `service`).
- **`builtin/**`** never imports the integration root or `plugin`, and, outside its tests, never imports `runtime` (depguard `builtin`, `builtinruntime`).
- **The built-in tools and the providers never see each other.** The tools (`builtin/http`, `builtin/checksum`, `builtin/archive/**`, `builtin/maven`, `builtin/npm`, `builtin/image`, `builtin/process`, `builtin/container`) never import a provider (`builtin/github`, `gitlab`, `argo`), nor a provider a tool: they meet only in `builtin/toolkit.go`, the providers through `service.ArtifactSource` (depguard `tools`, `providers`).
- **`github.com/mholt/archives`**, and the decoders it is configured with (`github.com/klauspost/compress`, `github.com/mikelolasagasti/xz`, `github.com/ulikunitz/xz`), are imported only by `builtin/archive/codecs`: every call to them stays behind its `Codec`s (depguard `archives`).
- **`github.com/google/go-containerregistry`** is imported only by `builtin/image`: every call to it stays behind its `Reader` (depguard `images`).
- **`github.com/failsafe-go/failsafe-go`** is confined to where it is used: `retrypolicy` and the root package only in `integration/service/workspace` (the one retry helper) (depguard `failsaferetry`, `failsaferoot`).
- **`plugin/**`** never imports `service` or `builtin`: extensions are not providers (depguard `plugin`).
- **`runtime/**`** never imports the integration root, `service`, `builtin` or `plugin` (depguard `runtime`).
- **The integration root never imports `plugin`; `plugin` imports the root** (the compiler's import-cycle rule).
- **The started plugins are listed by `service.PluginService` alone:** the run, for its report, and the plugins use case both call its `List`, and no other code builds that list (review).

#### Wiring

- **Outside a package's `fx.go` and `internal/cmd`, production code uses fx only to declare `fx.In` params structs;** every lifecycle hook is appended in `fx.go` by an unexported provider (`newHooked<X>`) that builds the value with its plain constructor, appends a named hook and returns it (forbidigo).
- **`cmd` is the only composition root, and every package or module that provides to a graph has one entry point, `NewFxOption(opts ...Option) fx.Option`,** which composes its own packages only and takes options only where its graph has variants (the options pattern: `plugin.WithConfigure()`, `plugin.WithoutSettings()`, `telemetry.WithTracing()`); `cmd` adds every module's option. No type exists to switch behaviour through the graph: no typed flag is supplied to the graph and read as an optional field. The API event encoder is always provided. `app.NewFxOption`, the base graph, takes `app.WithTracing()` and `app.WithPondPools(…)` the same way and never a command's graph (`cmd`, which creates the application, adds it), and the error output's `zapcore.WriteSyncer` carries a name tag. `cmd` composes every command's graph with one `newFxOption(opts ...graphOption)`: fx resolves lazily, so the graph holds what any command may need, and only what cannot coexist or must be built is an option (`withPlugins`, `withStepGroups`, `asServer`, `asStdioServer`); no command has a graph function of its own (depguard `serviceimplementations`; `TestGraphs`, which proves a graph builds only what its command uses; `TestNewFxOptionResolvesLazily`; review).
- **Tracing is switched on where a scenario run is executed** (`run`'s `execute` and `executionRunner.Run`, with `app.WithTracing()`), never in a graph (review).
- **`plugin.WithConfigure()` is passed only to the graphs that run scenarios, and `plugin.WithoutSettings()` only to the vocabulary commands' graph** (`TestRunGraphConfiguresThePlugins`, `TestValidateGraphStartsThePlugins`, `TestVocabularyGraphStartsThePlugins`; review).
- **The server's graph launches the plugins once, with their settings checked, and never configures them** (`TestServerGraph`; review).
- **`plugin.NewFxOption()` enters a graph once** (fx refuses a second provide; `TestGraphs`).
- **Only per-invocation input enters the graph from outside:** `config.BuildInfo`, the loaded `config.Configuration` and its `*config.SecretMask`, which `app.NewFxOption` supplies. No graph loads the configuration (review).
- **The other options a command's graph adds to the base graph are graph options or test decorations, never values;** fx builds everything else (review).
- **One graph per execution.** The server's graph runs no scenario. Each execution runs in an application graph of its own, with its own mask, plugins, tracer and report: a plugin process belongs to one execution's graph and is never shared across executions (`TestGraphs`; review).
- **A component takes the pool from the graph and keeps its `Go`;** `pkg/event` takes it as an argument (`submit func(task func()) error`) and imports no pool (review).

#### The service layer and its events

- **One stateful component, in `execution/service/scheduler`; events through `pkg/event`:** the scheduler holds every execution behind `service.ExecutionService`, and the use cases reach it only through that contract (review).
- **Each folder has one owner, which makes and removes it.** A scenario's files never outlive it (review).
- **The fold (`RunState`) does no I/O, takes no lock and reads no clock** (review).
- **Every reader of a run's state folds with `RunState`** (the report, the commands, the API), and none keeps a fold of its own (review).
- **A producer publishes and forgets.** In `execution/service/runner`, the event publishers hold the run's `publish` and their state in fields (a scenario's in its `scenarioHookState`, never in a ctx key) and never read an event back (review).
- **A subscriber folds its own `RunState`.** Each reader of a run's events is a blocking subscriber of the run's bus and never publishes on it; one that needs the run's state applies the events to a `RunState` of its own (review).

#### Configuration

- **The host's paths are resolved once, at load,** into `config.HostFiles`, and each tool's constructor takes only its own paths. A tool never looks a path up in the environment; what a missing file means is the tool's to say (review).
- **`Load` validates the structure only; what a command needs beyond it is a `config.Requirement`.** A credential check never goes in `Load` or in a `validate` of the configuration's shape (review).
- **A command declares its requirements when it loads the configuration** (`configFlags.load`), and `Configuration.Require` checks only those, so a command that calls no service needs no credentials (review).
- **Custom types come only from the configuration (`spec.types`) and the project's index (`types`),** and are resolved at the host by `runtime.NewParameterTypes`, when the sources declare their sentences; a plugin never defines one (review).

#### Commands and use cases

- **Every command loads its configuration through `configFlags.load`,** before any graph, and passes it to its handler; the requirements it declares are its `needs` (review).
- **A handler and a sub-function per command:** the handler receives the build and the loaded configuration and calls `execute` with the sub-function, which receives what the graph built and prints its result (review).
- **One use-case contract:** `usecase.UseCase[R, O any]` with `Execute(ctx, R) (O, error)`; a use case that is one function is built with `usecase.NewUseCase`, one with helper methods is a struct (review).
- **Each `internal/*/usecase` is one flat package,** with files by subject, not by role (review).

#### Language and binding

- **godog stays out of every contract** (depguard `godog`, partly). `step.Table` and `step.DocString` are the only block models a bound function takes (review).
- **The contracts stay apart.** `integration/service` exposes `Repository` and `Engine` separately, for providers. Only `integration/builtin` combines them (`builtin.Driver`) (review).
- **The vocabulary stays in the integration root.** Only Sauron binds its sentences; providers implement methods and never see the vocabulary (review).
- **Anything else that needs the sentences reads them through `integration.SentenceCatalog`,** never a list of its own (review).
- **Sentences are declared, not written as regular expressions.** Every sentence, Sauron's or a plugin's, is a `step/expression` declaration. godog receives only what it converts itself (strings and the block); typed values come from the binder (review).
- **Core sentences use built-in placeholders only** (`TestSentenceDeclarations` declares them against the built-in types alone, so a core sentence with a custom type does not declare).
- **No step interception.** Each bound method gets the scenario's ctx as it is. The only layer between godog and a method is the scenario's `runtime.Binder`; it neither wraps the ctx nor adds other behaviour (review).
- **The binder delivers the type.** Methods build nothing from raw text. A value goes to a defined type other than its own (a named string, a named int) only through a decoder or `UnmarshalText`, never by kind. An invalid value fails before the method runs (review).
- **Dynamic values are filled before the method, never by it.** No method or provider renders a template; it receives the filled, decoded value (review).
- **One table entry per sentence, carrying its own bind.** A closure in the integration root only maps arguments, never logic; there is no step-type abstraction and no `sc.Step` line of a sentence's own (review).
- **An optional table makes a second sentence bound to the same method.** The form without the table goes through a closure that passes nil, never an adapter or a hook (review).
- **Git-only sentences are always bound,** whatever the engine, and never left undefined; they are entries of `coreSentences` like the rest, with `needsGitEngine: true`, never a list of their own (review).
- **`check` and the web app's validation check literal values only through `SentenceCatalog.Check`,** for every placeholder type, never by matching sentences itself (review).

#### Providers

- **Each role sees only its part of the State;** providers hand the role to the building block that needs it and keep no reference of their own (the type system).
- **A provider's client is built inside the driver factory:** none is provided to a graph and none is nil (review).
- **An unknown kind fails loudly.** A repository or engine kind that no switch knows is an error naming it, never a fallback to another kind (review).
- **Unsupported is an error.** What a provider cannot do returns its `errUnsupported`, matching the list under "What each built-in integration does not support" in [the language](https://raitonbl.github.io/sauron/reference/language/#the-language) (review).
- **What a provider has no method for is refused by the catalog,** never returned as its `errUnsupported`: the start on a pull request, on GitHub (`ErrNoMergeRequestStart`) (review).
- **One state per scenario.** A provider value belongs to one scenario; scenarios never share state (review).
- **The State changes only while a step runs.** Nothing writes to it from a goroutine that outlives its step (`go test -race`, indirectly; review).
- **A plugin changes the State only through the changes its response carries,** values and files, applied before the step ends (review).
- **Undo at creation.** A provider pushes an undo onto its own `lifecycle.UndoStack` the moment it creates something (review).
- **Runs are cancelled or stopped, never deleted;** an undo never rewrites the history of an existing branch. The project's CI variables are the one shared resource kind: only a plain one is written, and an undo deletes it or puts its old value back (review).
- **Sentences return the context they were given,** because godog refuses a nil one (review).

### Exceptions

- Against **The service layer** (this file): `runner`'s tests may import `discovery` to parse real files.
- Against **Every command loads its configuration through `configFlags.load`** and **A handler and a sub-function per command** (this file): `export commands` and `export configuration` load no configuration and build no graph, and `version` prints the client's version before it loads one, so a configuration that does not load still leaves that line; the two exports read the command tree and the configuration's declared keys, never a value.

### Verification

`make cli/lint` runs depguard and forbidigo, in `cli.yaml`'s `lint` job; `go build` refuses an import cycle. `make cli/test` runs `TestGraphs`, `TestServerGraph`, the three plugin tests of the run, validate and vocabulary graphs, and `TestSentenceDeclarations`, in `cli.yaml`'s `test` job (`make cover`). The rest is checked in review.

## VI. Simplicity and engineering discipline

### Mandatory

- **Files are read and written with `os`; no filesystem is injected; a path is an input** (a flag, the configuration, the environment) (depguard `afero`, partly; review).
- **A command has only the flags it reads.** One `configFlags` bundle holds every flag that shapes the configuration, and a command binds only its own through the bind methods. Each flag is defined once, in the bundle, never copied (review).
- **A result shown by both adapters is declared once, in `usecase`:** `cmd` and `rest` print or encode the same struct; `rest` adds only `href` (review).
- **Negation is explicit.** Each negated sentence has its own method (`NoJobShouldExist`, `JobLogShouldNotContain`, `JobLogShouldNotMatch`, `NoWorkflowShouldBeTriggered`); there is no negating wrapper (review).
- **Shared rules live in the building blocks** (`execution/integration/service/lifecycle`, `execution/integration/service/expect`); a provider implements only the calls to its service (review).

### Verification

Review.

## VII. Reliability and observability

### Mandatory

- **One client.** Every outbound call uses the graph's one `*http.Client` (`internal/app`), so every request is traced and logged, and the graph's stop closes its idle connections (forbidigo `http.DefaultClient`, `http.DefaultTransport`, `http.Get`, `http.Post`, `http.Head`, `http.PostForm`; `TestNewHTTPClientClosesIdleConnectionsOnStop`).
- **No global tracer in Sauron.** Spans come from the graph's `trace.TracerProvider`. A component that only records spans takes the graph's one `trace.Tracer`, which `internal/app/telemetry` provides; no other package names or builds a tracer; only what instruments a transport (HTTP, gRPC) takes the provider itself; nothing calls `otel.Tracer` or sets OpenTelemetry's globals (forbidigo `otel.Tracer`, `otel.SetTracerProvider`, `otel.GetTracerProvider`, `otel.SetTextMapPropagator`).
- **A span ends with `telemetry.End(span, err)`** (review).
- **Only the graphs that run scenarios trace;** the other graphs keep the no-op tracer (`TestGraphs`).
- **One function maps an error to the exit status:** 0, 1 (failed), 2 (errored), 3 (cancelled), 64 (usage), 69 (unreachable) or 130 (a signal ended a command that runs no execution), by `cmd.KindOf` (`TestExitStatus`, `TestKindOf`, `TestSignalled`).
- **Only `cmd/exit.go` exits, and only `cmd/main.go` builds the root context** (forbidigo `os.Exit`, `context.Background`, `context.TODO`, tests included). `killStepGroupsAndExit` kills the steps' process groups before `os.Exit`, so no path out of the process leaves a step running (`TestForcedExitKillsStepGroups`). A test takes `t.Context()` (forbidigo `context.Background`, `context.TODO`).
- **The scheduler's stop hook is the backstop:** at its graph's stop the scheduler stops every execution and waits for the runs a cut-short stop cancelled; in the server's graph the plugin processes are closed before that wait (`TestNewFxOptionStopsTheExecutions`, `TestServerGraphStopWaitsForCancelledExecutions`, `TestServerGraphStopsThePluginsBeforeWaitingForTheRuns`).
- **The server stops once,** and prints one message on its second signal (`TestServeTwoSignalsMessage`).
- **One owner of the signals:** the command publishes one state, what it is doing now, and the signal handler alone reads it to decide what a signal does (`TestEscalatingSignals`).
- **A load failure is the command's own error,** so it prints one line and no event log of the graph's (review).
- **Handlers never write an error:** they call `fail`; one middleware, `rest.WriteErrors`, writes every error body, masked (forbidigo, gin's JSON renders; review).
- **A refused submit is an error the submitter handles** (review).
- **A panic in a task of any pool of the tree crashes the process,** as a goroutine's would (review).
- **A slot is taken before `ScenarioStartedEvent` and given back after the scenario's cleanup** (review).
- **Level 2 never waits for a subscriber:** every subscription of the event stream is a drop one (review).
- **Registries are retried only in the toolkit;** `image.Reader` makes a single attempt (depguard `failsaferetry`, partly; review).
- **Timeouts belong to the scenario.** A method waits for as long as the scenario's ctx allows and sets no deadline of its own; the language and the configuration offer none either ([the language](https://raitonbl.github.io/sauron/reference/language/#the-language)) (review).
### Exceptions

- Against **A panic in a task of any pool of the tree crashes the process** (this file): two task bodies recover their own and return it as the task's error (`panicAsError`, written once in each package), a suite's (`runSuites`) and a plugin start's (the registry's `launchAll`), so either fails its run with an error. No other task recovers.
- Against **No global tracer in Sauron** (this file): a plugin process, which has no graph, uses the globals.
- Against **Timeouts belong to the scenario** (this file): the stall timeouts of a download that is retried (`http.download.connect_timeout`, `read_timeout`), each bounding one attempt, never the step, and `registries.<x>.pull_wait`, which bounds the wait of `should exist` and `is downloaded as` ([Configuration](https://raitonbl.github.io/sauron/reference/configuration/#configuration)); in each, the scenario's ctx still wins.

### Verification

`make cli/lint` runs forbidigo and depguard, in `cli.yaml`'s `lint` job; `make cli/test` runs `TestGraphs` and every test with the race detector, in its `test` job (`make cover`). The rest is checked in review.

## VIII. Testing and quality

### Mandatory

- **`execution/service/runner/report`'s tests build the events by hand,** so they import neither godog, pond nor tracing (depguard `runnerreporttests`).
- **Every core sentence's example matches no other sentence,** a plugin's included (`TestSentenceExampleMatchesOneSentence`).
- **Files in tests are real.** A test writes the files it needs under `t.TempDir()` and passes their paths; a tool's test never sets the environment to name a path. A failure is produced as the OS produces it (a missing file, a file where a folder should be); a permission failure is made with `chmod 0o000`, and the test skips where that fails nothing (as root, or on a filesystem that ignores modes) (review).
- **Every exported document is guarded** by its JSON Schema (`api/<kind>/<version>/`), which the output is validated against, and which refuses another document, and by a golden under the exporter's `testdata/`; a change to a format changes both. A secret key of the configuration's document carries no default and no value (the exporters' tests).
- **The vocabulary is tested whole:** each sentence case names the method and the exact typed arguments it must receive, every method of the contracts has a sentence, and an invalid table or status never reaches the method (the integration root's vocabulary tests).

### Recommended

- **Graph-level tests swap dependencies with `fx.Decorate`,** such as the logger's `zapcore.WriteSyncer` (review).
- **The graph tests share one test plugin** (review).
- **Commands are tested through their sub-function,** with `usecasemock.MockBasedUseCase`; `serveWith` with `servicemock.MockBasedExecutionService` (review).
- **Cleanup is tested by behaviour:** call `Cleanup` and check the calls to the service (review).

### Exceptions

- Against the root's **File-based**: `internal/cmd/plugin_test.go` is the test plugin its package's tests share, and that package's one `TestMain` is in its `util_test.go`.
- Against **A test takes `t.Context()`** (this file): a test binary that serves as a plugin does so from a test too: its `TestMain` runs only `TestServePlugin` when it finds go-plugin's magic cookie, and that test serves on its `t.Context()`.

### Verification

`make cli/test` runs the tests, in `cli.yaml`'s `test` job (`make cover`); `make cli/lint` runs depguard, in its `lint` job. The rest is checked in review.

## X. Documentation and decision traceability

### Mandatory

- **Every core sentence carries a keyword, a description and an example** that parses as its own sentence, binds and decodes through the binder (`TestSentenceDeclarations`).

### Verification

`make cli/test` runs `TestSentenceDeclarations`, in `cli.yaml`'s `test` job (`make cover`).
