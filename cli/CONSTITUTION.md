# CLI constitution

The rules of the `cli` module. They add to the root [CONSTITUTION](../CONSTITUTION.md) and, within `cli`, win on conflict. What the code does and how it is laid out is in [README.md](README.md).

## Layering and dependencies

depguard enforces these in `cli`:

- **viper** lives only in `internal/app/config`; no other package imports it.
- **The page's renderer** (`internal/cmd/web`) never imports cobra, `internal/app`, `internal/usecase`, `internal/service` or `internal/integration`: it takes the document as data.
- **The application's core** (`internal/app/...`) never imports cobra, `internal/cmd`, `internal/usecase`, `internal/service` or `internal/integration`. Only `internal/cmd` imports `internal/app` itself; everything else takes what it provides by injection.
- **Use cases** (`internal/usecase/...`) never import cobra, pflag or `internal/cmd`.
- **The service layer** (`internal/service/...`) never imports cobra, `internal/cmd` or `internal/usecase`. It is one flat package that exports only what `cmd` and `usecase` use; its files are named by role, each service's implementation `<service>_service_implementation[_<part>].go`.
- **Integration:** nothing under `internal/integration` imports cobra, `internal/cmd`, `internal/usecase` or `internal/service`.
- **godog** may be imported only by `internal/service`, the integration root (step registration), `integration/runtime` and `integration/plugin`.
- **`service/**`** (the contracts and their building blocks, `lifecycle`, `expect` and `workspace`) never imports the integration root, `builtin`, `plugin` or `runtime`: a service sees shared values only through the roles declared in `service`.
- **`builtin/**`** never imports the integration root or `plugin`, and, outside its tests, never imports `runtime`.
- **The built-in tools and the providers never see each other.** The tools (`builtin/http`, `builtin/checksum`, `builtin/archive/**`, `builtin/maven`, `builtin/npm`, `builtin/image`, `builtin/process`, `builtin/container`) never import a provider (`builtin/github`, `gitlab`, `argo`), nor a provider a tool: they meet only in `builtin/toolkit.go`, the providers through `service.ArtifactSource`.
- **`github.com/mholt/archives`**, and the decoders it is configured with (`github.com/klauspost/compress`, `github.com/mikelolasagasti/xz`, `github.com/ulikunitz/xz`), are imported only by `builtin/archive/codecs`: every call to them stays behind its `Codec`s.
- **`github.com/google/go-containerregistry`** is imported only by `builtin/image`: every call to it stays behind its `Reader`.
- **`plugin/**`** never imports `service` or `builtin`: extensions are not providers.
- **`runtime/**`** never imports the integration root, `service`, `builtin` or `plugin`. What is service-specific (the decoders, the resolver, the step scope) is injected by the initializer.
- **testify** only in `_test.go` files and `**/mock/**`.

These are not enforced by a tool, but are rules all the same:

- **godog stays out of every contract.** `step.Table` and `step.DocString` are the only block models a bound function takes.
- **A child of `service` may import `service`; `service` never imports a child.** No depguard rule says so; the compiler's import-cycle rule catches it only for a child that already imports `service`.
- **Error prefixes follow the package:** `service:`, `lifecycle:`, `expect:`, `workspace:`, `runtime:`; a provider's or a tool's own errors carry its name (`gitlab:`, `archive:`).
- **Every filesystem access goes through `afero.Fs`**, with two exceptions, which use `os`:
  - resolving plugin files, because the plugin factory executes the binaries it finds there;
  - the scenario's folder and its files (the initializer, `service/workspace`, `builtin/http`, `builtin/archive`, `builtin/checksum`, `builtin/process`, and the toolkit itself, which reads the files, makes them executable and makes each run's folder), because steps and plugins share them by path as real files.

  A file the user names in the configuration (`http.tls.ca_file`, the netrc file) is not a scenario file: it goes through `afero.Fs`.
- **The contracts stay apart.** `integration/service` exposes `Repository` and `Engine` separately, for providers. Only `integration/builtin` combines them (`builtin.Driver`).
- **The vocabulary stays in the integration root.** Only Sauron binds its sentences (`internal/integration/vocabulary.go`); providers implement methods and never see the vocabulary. Anything else that needs the sentences reads them through `integration.Catalog` (`catalog.go`: `Definitions()`, `Check`, `Bind`), never a list of its own.
- **The integration root never imports `plugin`; `plugin` imports the root.** The plugins' registry is a `Source` of the root's catalog, so a graph that needs plugins adds `plugin.NewFxOptions()` beside `integration.NewFxOptions()`. No depguard rule says so; the compiler's import-cycle rule does.
- **The vocabulary page loads nothing from outside:** no CDN, no web fonts, no `<link>`, `src=`, `@import` or `url(`; CSS, script and document are inside the one file. `web`'s test enforces it.

## Configuration

- **The file is versioned.** It opens with `apiVersion` and `kind`, checked in `Load`, and holds every setting under `spec`; the environment and `--set` address the same keys without that level, and the file's `spec` is merged under them.
- **File values are decoded strictly; only text is parsed.** The file's `spec` is decoded with no weak typing (`checkSpec`), so every value has the YAML/JSON type of its field; only environment and `--set` text goes through the weak decode that parses text to the field's type.
- **`Load` validates the structure only; what a command needs beyond it is a `config.Requirement`.** A command declares its requirements when it loads the configuration (`loadConfig`), and `Configuration.Require` checks only those: `run` declares `config.Credentials` (the repository's token, the HTTP servers' secrets), `validate` and `vocabulary` none, so a command that calls no service needs no credentials. A credential check never goes in `Load` or in a `validate` of the configuration's shape.
- **Custom types come only from the configuration** (`spec.types`) and are resolved at the host by `runtime.NewTypes`, when the sources declare their sentences; a plugin never defines one.

## Wiring

- **One fx option per scope.** Every scope package exposes `NewFxOptions(...) fx.Option` (`app/telemetry`, `service`, `integration` and its `builtin`/`plugin`). The `usecase` package exposes one per use case instead, `New<Name>FxOptions`. `internal/app` has none: it is the base graph, run with `app.Execute`; `app/config` has none either: the configuration is loaded by the command, before the graph. `plugin.WithConfigure()` is the one extra option, which makes a graph configure the plugins, not only launch them. It is used only by `run`'s graph (through `NewRunFxOptions`), it requires `plugin.NewFxOptions()` in the same graph, and it builds the registry itself, since nothing else in that graph needs it.
- **Only per-invocation input enters the graph from outside:** `config.BuildInfo` and the loaded `config.Configuration`, which `app.Execute` supplies. No graph loads the configuration. The other extra options of `app.Execute` are scopes (`service`, a use case) or test decorations, never values. fx builds everything else.
- **Two providers in `builtin`, one per kind of per-scenario value:**
  - `newDriverFactory(cfg, hc)`, the drivers: one switch on the repository kind, one on the engine kind, clients built inside it, none in the graph and none nil;
  - `newToolkitFactory(cfg, build, hc, fs)`, the built-in tools (`builtin/toolkit.go`): built once, shared by every scenario's `Toolkit`, which the initializer builds on the scenario's `workspace` and its driver.
- **One client.** Every outbound call uses the graph's one `*http.Client` (`internal/app`), so every request is traced and logged. A concern reaches it only by joining the base graph's client group ([README](README.md#entry-point-and-wiring)), so neither side imports the other. A member wraps `c.Transport` (`http.DefaultTransport` when nil) and never depends on the others' order, which fx does not guarantee; wrappers whose order matters go in one member (telemetry's logs inside its span).
- **One pool.** Whatever runs in parallel runs on the graph's one `pond.Pool` (`internal/app`), sized by `execution.concurrency`; nothing starts its own goroutines for work the pool can carry, so the configuration bounds all of it. Work that must wait for its tasks submits them through a group (`pool.NewGroup()`).
- **No global tracer in Sauron.** Spans come from the graph's `trace.TracerProvider`. A component that only records spans takes the graph's one `trace.Tracer`, which `internal/app/telemetry` provides; no other package names or builds a tracer; only what instruments a transport (HTTP, gRPC) takes the provider itself; nothing calls `otel.Tracer` or sets OpenTelemetry's globals. A span ends with `telemetry.End(span, err)`. Only a plugin process, which has no graph, uses the globals.
- **Anonymous fx structs.** `fx.In`/`fx.Out` parameter and result types are anonymous structs, never named types.
- **Graph-level tests** swap dependencies with `fx.Decorate`: the filesystem, and the logger's `zapcore.WriteSyncer`. The use cases share one test plugin (`plugin_test.go`, the package's one `TestMain`), which refuses the settings it is sent under `refuse`: validate's tests send it, so its graph fails if it ever configures, and run's tests check it is configured.
- **`plugin.NewFxOptions()` enters a graph once.** `integration.NewFxOptions()` does not include it: the run, validate and vocabulary use cases each add it, and a graph that would include two of them drops one inclusion (`TestNewValidateCmd` fails otherwise).

## Commands and use cases

- **One cobra file per command:** `[command].go` or `[command]_[subcommand].go`, with a builder named `New<Command>Cmd`.
- **A command has only the flags it reads.** One `configFlags` bundle holds every flag that shapes the configuration, and a command binds only its own through the bind methods: `bindSource` (`--config`, `--set`) on every command that reads the configuration, `bindEngine`, `bindRepositoryKind`, and `bindTarget` (what the scenarios run against) only on the commands that run them. Each flag is defined once, in the bundle, never copied.
- **Every command loads its configuration through `loadConfig`,** before any graph, and passes it to its handler; the requirements it declares are the helper's `needs`. A failure is the command's own error, so it prints one line and no event log of the graph's. `version` loads none.
- **A handler and a sub-function per command:**
  - the handler (`run`, `validate`, `vocabulary`) receives the build and the loaded configuration, and calls `app.Execute` with the sub-function, adding its use case and, for the commands that read scenarios, the service layer (`service.NewFxOptions()`);
  - the sub-function (`runWith`, `validateWith`, `vocabularyWith`) receives the use case and prints its result.
- **One use-case contract:** `usecase.UseCase[R, O any]` with `Execute(ctx, R) (O, error)`. `internal/usecase` is one flat package: its files are split by role, like every other package: `api.go` the contract, `types.go` every use case's `<Name>Request`/`<Name>Result` (and the vocabulary document's types), `fx.go` every `New<Name>FxOptions`, and `<name>_use_case.go` each implementation with its `New<Name>UseCase` returning `UseCase[<Name>Request, *<Name>Result]`; tests mirror them. Every name carries its use case's prefix.
- **Only `cmd/main.go` exits**, and only it builds the root context (forbidigo bans `os.Exit`, `context.Background` and `context.TODO` everywhere else, tests included). Everything below takes the caller's ctx, down to the libraries that accept one; a test takes `t.Context()`. A test binary that serves as a plugin does so from a test too: its `TestMain` runs only `TestServePlugin` when it finds go-plugin's magic cookie, and that test serves on its `t.Context()`.

## Language and binding

- **Sentences are declared, not written as regular expressions.** Every sentence, Sauron's or a plugin's, is a `step/expression` declaration. godog receives only what it converts itself (strings and the block); typed values come from the binder.
- **Every core sentence carries a keyword, a description and an example** that parses as its own sentence, binds and decodes through the binder; `TestSentenceDeclarations` enforces it. The example matches no other sentence, a plugin's included; `TestSentenceExampleMatchesOneSentence` enforces it.
- **Core sentences use built-in placeholders only.** `TestSentenceDeclarations` declares them against the built-in types alone, so a core sentence with a custom type does not declare.
- **No step interception.** Each bound method gets the scenario's ctx as it is. The only layer between godog and a method is the scenario's `runtime.Binder`: it fills each value's dynamic values through its resolver, decodes or converts the value to the method's parameter type, and runs the call inside the State's step scope. It neither wraps the ctx nor adds other behaviour.
- **The binder delivers the type.** Methods build nothing from raw text: `{glob}` arrives as `step.Glob`, `{regexp}` as `*regexp.Regexp`, `{status}` as `service.Status`, and each table as typed rows (`[]service.Variable`, `[]service.JobRow`, `[]string`). Tables are decoded through `runtime.WithDecoder`, with the decoders registered from the integration root (`vocabulary.go`); `runtime` never imports `service`. A `{status}` needs no decoder: `service.Status` implements `UnmarshalText`, which `step.Convert` calls. A value goes to a defined type other than its own (a named string, a named int) only through a decoder or `UnmarshalText`, never by kind. An invalid value fails before the method runs. A custom placeholder's value is checked against its type the same way, before the plugin is called, and delivered as its base value.
- **Dynamic values are filled before the method, never by it.** No method or provider renders a template; it receives the filled, decoded value.
- **Timeouts belong to the scenario.** A method waits for as long as the scenario's ctx allows and sets no deadline of its own; the language and the configuration offer none either ([README](README.md#the-language)). The one exception is the stall timeouts of a download that is retried (`http.download.connect_timeout`, `read_timeout`): each bounds one attempt, never the step, and the scenario's ctx still wins.
- **Contracts are shaped by behaviour, not by sentence** (`VersionIsStaged(ctx, eco, path, version)`, `WorkflowIsStartedOnBranch(ctx, variables)`).
- **Negation is explicit.** Each negated sentence has its own method (`NoJobShouldExist`, `JobLogShouldNotContain`, `JobLogShouldNotMatch`, `NoWorkflowShouldBeTriggered`); there is no negating wrapper.
- **One table entry per sentence, carrying its own bind:** each entry of `core` (`vocabulary.go`) holds the sentence and `bind`, `func(Scope) runtime.Invoker`, which is `runtime.Method(fn)`. `fn` is a contract method, or a closure in the integration root that only maps arguments (`withoutVariables`, `versionIsStaged`), never logic. `Catalog.Bind` binds every definition, Sauron's and the plugins', through the one path, `Binder.StepFunc(declaration, invoker)`; there is no step-type abstraction and no `sc.Step` line of a sentence's own.
- **godog's argument rule:** godog calls a step function with only as many arguments as the step has, so an optional table makes a second sentence bound to the same method ([README](README.md#integration-internalintegration), `vocabulary.go`). The form without the table goes through a closure that passes nil, never an adapter or a hook.
- **Git-only sentences are always bound,** whatever the engine, and never left undefined; what they do with an engine that cannot serve them is in the README's [language](README.md#the-language). They are entries of `core` like the rest, with `requires: GitEngine`, never a list of their own; `validate` recognises them only through `Catalog.Check`, and the vocabulary only through `Catalog.Definitions()` (`Unsupported`).
- **`validate` checks literal values only through `Catalog.Check`,** for every placeholder type, never by matching sentences itself.
- **An unknown kind fails loudly.** A repository or engine kind that no switch knows is an error naming it, never a fallback to another kind.

## Providers

- **Files are named by role,** without the package prefix; `<provider>.go` is the entry file. Git providers split into `repository_*.go` (the `Repository`) and `engine_*.go` (the `CI`).
- **Shared rules live in the building blocks** (`service/lifecycle`, `service/expect`); a provider implements only the calls to its service (`lifecycle.WorktreeHost`, `lifecycle.RunRecorder`/`RunFinder`, `expect.Source`).
- **Unsupported is an error.** What a provider cannot do returns its `ErrUnsupported`, matching the specification's Service support tab.
- **One state per scenario.** A provider value belongs to one scenario; scenarios never share state. A Git provider reads its project only through `requireProject()`.
- **The State changes only while a step runs.** Nothing writes to it from a goroutine that outlives its step. A plugin changes it only through the changes its response carries, values and files, applied before the step ends.
- **Each folder has one owner, which makes and removes it.** The execution service owns the run's folder, the executor each feature file's, the integration's initializer each scenario's. A scenario's files never outlive it.
- **Each role sees only its part of the State:** a repository gets `service.RepositoryState` (only it records the `GitRef`), an engine `service.EngineState` (only it records the `Workflow`), the repository's own CI `service.CIState`. Its one implementation is `runtime.State`. Providers hand the role to the building block that needs it and keep no reference of their own.
- **Undo at creation.** A provider pushes an undo onto its own `lifecycle.Undo` the moment it creates something ([README](README.md#service-building-blocks-internalintegrationservicelifecycle-serviceexpect), `lifecycle.Undo`). Runs are cancelled or stopped, never deleted; an undo never rewrites the history of an existing branch. There are no shared resource kinds.
- **Sentences return the context they were given,** because godog refuses a nil one.

## Tests

- **The mocks:**
  - `<pkg>/mock`: `usecasemock.MockBasedUseCase`, `servicemock.MockBased{ExecutionService,DiscoveryService}` (`internal/service/mock`), `integrationmock.MockBased{Catalog,Source}`, `servicemock.MockBased{Repository,Engine,GitEngine,RepositoryState,EngineState,FileState,ValueState,Downloader,Checksum,Archive,Artifacts,ArtifactSource,Packages,Files,Images,Runs,Containers}` (`internal/integration/service/mock`) (`MockBasedGitEngine` embeds `MockBasedEngine`), `builtinmock.MockBasedToolkit` (`internal/integration/builtin/mock`), which embeds the nine contract mocks and answers `Cleanup` itself;
  - `_test.go`: `service.MockBased{Executor,Initializer,Logs,WriteCloser,Fs}` (the executor is unexported, and godog is denied to `integration/mock`, so these are test files), `cmd.MockBasedWriter`, `plugin.MockBased{Extension,Factory,ExtensionFactory}`, `integration.MockBased{Cleaner,Source}` (`integration`'s own tests cannot import `integration/mock`: an import cycle), `builtin.MockBasedCleanable{Repository,Engine}`, `builtin.MockBased{Downloader,Hasher,Archiver,Resolver,ImageReader,Runner,Containers}` (the toolkit's view of each tool), `argo.MockBasedClient`, `lifecycle.MockBased{WorktreeHost,WorktreeStater,RunFinder,PendingBranch,RunRecorder}`, `expect.MockBased{Source,TriggerSource,Locator}`.
- **Commands** are tested through their sub-function, with `usecasemock.MockBasedUseCase`. A command that writes files does so through the injected `afero.Fs`, so it is tested on `MemMapFs`.
- **The vocabulary document is guarded** by its JSON Schema (`api/vocabulary/<version>/`), which the use case's output is validated against, and by the golden `internal/usecase/testdata/vocabulary.yaml`; a change to the format changes both.
- **The vocabulary is tested whole:** each sentence case names the method and the exact typed arguments it must receive, every method of the contracts has a sentence, and an invalid table or status never reaches the method.
- **Cleanup** is tested by behaviour: call `Cleanup` and check the calls to the service.
- **Clients without interfaces of our own:**
  - **GitLab** tests use client-go's generated gomock mocks (`gltest.NewTestClient(t)`, expectations on `tc.Mock<Service>`). Only tests import them, so gomock (`go.uber.org/mock`, a direct dependency) is not linked into the binary. What no service method covers, the artifacts streamed with `client.NewRequest` and `client.Do`, is tested on a real client served in-process by an `http.ServeMux`, with the mocked services set on it (`newStreamingEngine`).
  - **GitHub and the Argo `HTTPClient`** tests serve a fake from an `http.ServeMux` through an in-process `RoundTripper` (GitHub: `newFake(t)`, routes with `f.on`/`f.handle`). There is no socket and no leftover goroutine, so it works in `synctest` bubbles, and a request no route answers fails the test.
