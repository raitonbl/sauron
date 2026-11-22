# CLI constitution

The rules of the `cli` module. They add to the root [CONSTITUTION](../CONSTITUTION.md) and, within `cli`, win on conflict. What the code does and how it is laid out is in [README.md](README.md).

## Layering and dependencies

depguard enforces these in `cli`:

- **viper** lives only in `internal/app/config`; no other package imports it.
- **The page's renderer** (`internal/cmd/web`) never imports cobra, `internal/app`, `internal/usecase`, `internal/engine` or `internal/integration`: it takes the document as data.
- **The application's core** (`internal/app/...`) never imports cobra, `internal/cmd`, `internal/usecase`, `internal/engine` or `internal/integration`. Only `internal/cmd` imports `internal/app` itself; everything else takes what it provides by injection.
- **Use cases** (`internal/usecase/...`) never import cobra, pflag or `internal/cmd`.
- **The engine** (`internal/engine/...`) never imports cobra, `internal/cmd` or `internal/usecase`; `language` never imports `engine` itself.
- **Integration:** nothing under `internal/integration` imports cobra, `internal/cmd`, `internal/usecase` or `internal/engine`.
- **godog** may be imported only by `internal/engine`, the integration root (step registration), `integration/runtime` and `integration/plugin`.
- **`service/**`** (the contracts and their building blocks, `lifecycle` and `expect`) never imports the integration root, `builtin`, `plugin` or `runtime`: a service sees shared values only through the roles declared in `service`.
- **`builtin/**`** never imports the integration root or `plugin`, and, outside its tests, never imports `runtime`.
- **`plugin/**`** never imports `service` or `builtin`: extensions are not providers.
- **`runtime/**`** never imports the integration root, `service`, `builtin` or `plugin`. What is service-specific (the decoders, the resolver, the step scope) is injected by the initializer.
- **testify** only in `_test.go` files and `**/mock/**`.

These are not enforced by a tool, but are rules all the same:

- **godog stays out of every contract (P5).** `step.Table` and `step.DocString` are the only block models a bound function takes.
- **A child of `service` may import `service`; `service` never imports a child.** No depguard rule says so; the compiler's import-cycle rule catches it only for a child that already imports `service`.
- **Error prefixes follow the package:** `service:`, `lifecycle:`, `expect:`, `runtime:`; a provider's own errors carry its name (`gitlab:`).
- **Every filesystem access goes through `afero.Fs`**, except resolving plugin files: it reads the OS filesystem because the plugin factory executes the binaries it finds there.
- **The contracts stay apart.** `integration/service` exposes `Repository` and `Engine` separately, for providers. Only `integration/builtin` combines them (`builtin.Driver`).
- **The vocabulary stays in the integration root.** Only Hecate binds its sentences (`internal/integration/vocabulary.go`); providers implement methods and never see the vocabulary. Anything else that needs the sentences reads them through `integration.Sentences` (`catalog.go`), built from the lists the binder registers, never a list of its own.
- **The vocabulary page loads nothing from outside:** no CDN, no web fonts, no `<link>`, `src=`, `@import` or `url(`; CSS, script and document are inside the one file. `web`'s test enforces it.

## Configuration

- **The file is versioned.** It opens with `apiVersion` and `kind`, checked in `load`, and holds every setting under `spec`; the environment and `--set` address the same keys without that level, and the file's `spec` is merged under them.
- **File values are decoded strictly; only text is parsed.** The file's `spec` is decoded with no weak typing (`checkSpec`), so every value has the YAML/JSON type of its field; only environment and `--set` text goes through the weak decode that parses text to the field's type.
- **Custom types come only from the configuration** (`spec.types`) and are resolved at the host, when the plugins' sentences are declared; a plugin never defines one.

## Wiring

- **One fx option per scope.** Every scope package exposes `NewFxOptions(...) fx.Option` (`app/config`, `app/telemetry`, `engine` and its `language`/`orchestrator`/`executor`, each use case, `integration` and its `builtin`/`plugin`). `internal/app` has none: it is the base graph, run with `app.Execute`.
- **Only per-invocation input enters the graph from outside:** `config.BuildInfo`, and the `config.Option`s that the flags name, through `config.WithSources`. The other extra options of `app.Execute` are scopes (`engine`, a use case) or test decorations, never values. fx builds everything else.
- **One provider of drivers.** `builtin` provides only `newDriverFactory(cfg, hc)`: one switch on the repository kind, one on the engine kind, clients built inside it, none in the graph and none nil.
- **One client.** Every outbound call uses the graph's one `*http.Client` (`internal/app`), so every request is traced and logged. A concern reaches it only by joining the base graph's client group ([README](README.md#entry-point-and-wiring)), so neither side imports the other. A member wraps `c.Transport` (`http.DefaultTransport` when nil) and never depends on the others' order, which fx does not guarantee; wrappers whose order matters go in one member (telemetry's logs inside its span).
- **No global tracer in Hecate.** Spans come from the graph's `trace.TracerProvider`, passed to whatever records them; nothing calls `otel.Tracer` or sets OpenTelemetry's globals. A span ends with `telemetry.End(span, err)`. Only a plugin process, which has no graph, uses the globals.
- **Anonymous fx structs.** `fx.In`/`fx.Out` parameter and result types are anonymous structs, never named types.
- **Graph-level tests** swap dependencies with `fx.Decorate`: the filesystem, and the logger's `zapcore.WriteSyncer`.
- **`plugin.NewFxOptions()` enters a graph once.** `integration.NewFxOptions()` and the validate and vocabulary use cases include it; a graph that would include two of them drops one inclusion (`TestNewValidateCmd` fails otherwise).

## Commands and use cases

- **One cobra file per command:** `[command].go` or `[command]_[subcommand].go`, with a builder named `New<Command>Cmd`.
- **A command has only the flags it reads.** `sourceFlags` (where the configuration comes from) go on every command that reads it; `targetFlags` (what the scenarios run against) only on the commands that run them. A command that needs one of them alone binds that flag's own definition (`engineFlag`, `repositoryFlags.bindKind`), never a copy.
- **A handler and a sub-function per command:**
  - the handler (`run`, `validate`, `vocabulary`) receives the build and the extra `fx.Option`s (the configuration's sources), and calls `app.Execute` with the sub-function, adding its use case and, for the commands that read scenarios, the engine;
  - the sub-function (`runWith`, `validateWith`, `vocabularyWith`) receives the use case and prints its result.
- **One use-case contract:** `usecase.UseCase[R, O any]` with `Execute(ctx, R) (O, error)`. Each `internal/usecase/<name>` has its `Request`/`Result` types and a `NewUseCase` returning `usecase.UseCase[Request, *Result]`.
- **Only `cmd/main.go` exits**, and only it builds the root context (forbidigo bans `os.Exit` and `context.Background` elsewhere outside tests).

## Language and binding

- **Sentences are declared, not written as regular expressions.** Every sentence, Hecate's or a plugin's, is a `step/expression` declaration. godog receives only what it converts itself (strings and the block); typed values come from the binder.
- **Every core sentence carries a keyword, a description and an example** that parses as its own sentence, binds and decodes through the binder; `TestSentenceDeclarations` enforces it.
- **Core sentences use built-in placeholders only.** `runtime.Parse` resolves no custom type, so a core sentence with one does not declare.
- **No step interception.** Each bound method gets the scenario's ctx as it is. The only layer between godog and a method is the scenario's `runtime.Binder`: it fills each value's dynamic values through its resolver, decodes or converts the value to the method's parameter type, and runs the call inside the State's step scope. It neither wraps the ctx nor adds other behaviour.
- **P8, the binder delivers the type.** Methods build nothing from raw text: `{glob}` arrives as `step.Glob`, `{regexp}` as `*regexp.Regexp`, `{status}` as `service.Status`, and each table as typed rows (`[]service.Variable`, `[]service.JobRow`, `[]string`). Tables are decoded through `runtime.WithDecoder`, with the decoders registered from the integration root (`vocabulary.go`); `runtime` never imports `service`. A `{status}` needs no decoder: `service.Status` implements `UnmarshalText`, which `step.Convert` calls. A value goes to a defined type other than its own (a named string, a named int) only through a decoder or `UnmarshalText`, never by kind. An invalid value fails before the method runs. A custom placeholder's value is checked against its type the same way, before the plugin is called, and delivered as its base value.
- **Dynamic values are filled before the method, never by it.** No method or provider renders a template; it receives the filled, decoded value.
- **Timeouts belong to the scenario.** A method waits for as long as the scenario's ctx allows and sets no deadline of its own; the language and the configuration offer none either ([README](README.md#the-language)).
- **Contracts are shaped by behaviour, not by sentence** (`VersionIsStaged(ctx, eco, path, version)`, `WorkflowIsStartedOnBranch(ctx, variables)`).
- **Negation is explicit.** Each negated sentence has its own method (`NoJobShouldExist`, `JobLogShouldNotContain`, `JobLogShouldNotMatch`, `NoWorkflowShouldBeTriggered`); there is no negating wrapper.
- **One `sc.Step` line per sentence:** `sc.Step(b.Bind(sentenceX, fn))`. `fn` is a contract method, or a closure in the integration root that only maps arguments (`withoutVariables`, `versionIsStaged`), never logic. Binding is explicit, with no step-type abstraction.
- **godog's argument rule:** godog calls a step function with only as many arguments as the step has, so an optional table makes a second sentence bound to the same method ([README](README.md#integration-internalintegration), `vocabulary.go`). The form without the table goes through a closure that passes nil, never an adapter or a hook.
- **Git-only sentences are always bound,** whatever the engine, and never left undefined; what they do with an engine that cannot serve them is in the README's [language](README.md#the-language). They are declared once, in `gitBindings` (`vocabulary.go`: the sentence and how it binds on a `GitEngine`), which `bindToEngine` binds from, so they are the one exception to a literal `sc.Step` line each; `validate` recognises them only through `integration.GitOnly`, and the vocabulary only through `integration.Sentences(gitEngine)`, never a list of their own.
- **`validate` checks custom values only through `plugin.Registry.Check`,** never by matching plugins' sentences itself.
- **An unknown kind fails loudly.** A repository or engine kind that no switch knows is an error naming it, never a fallback to another kind.

## Providers

- **Files are named by role,** without the package prefix; `<provider>.go` is the entry file. Git providers split into `repository_*.go` (the `Repository`) and `engine_*.go` (the `CI`).
- **Shared rules live in the building blocks** (`service/lifecycle`, `service/expect`); a provider implements only the calls to its service (`lifecycle.WorktreeHost`, `lifecycle.RunRecorder`/`RunFinder`, `expect.Source`).
- **Unsupported is an error.** What a provider cannot do returns its `ErrUnsupported`, matching the specification's Service support tab.
- **One state per scenario.** A provider value belongs to one scenario; scenarios never share state. A Git provider reads its project only through `requireProject()`.
- **The State changes only while a step runs.** Nothing writes to it from a goroutine that outlives its step. A plugin changes it only through the changes its response carries, applied before the step ends.
- **Each role sees only its part of the State:** a repository gets `service.RepositoryState` (only it records the `GitRef`), an engine `service.EngineState` (only it records the `Workflow`), the repository's own CI `service.CIState`. Its one implementation is `runtime.State`. Providers hand the role to the building block that needs it and keep no reference of their own.
- **Undo at creation.** A provider pushes an undo onto its own `lifecycle.Undo` the moment it creates something ([README](README.md#service-building-blocks-internalintegrationservicelifecycle-serviceexpect), `lifecycle.Undo`). Runs are cancelled or stopped, never deleted; an undo never rewrites the history of an existing branch. There are no shared resource kinds.
- **Sentences return the context they were given,** because godog refuses a nil one.

## Tests

- **The mocks:**
  - `<pkg>/mock`: `usecasemock.MockBasedUseCase`, `executormock.MockBasedExecutor`, `orchestratormock.MockBased{Orchestrator,Discovery}`, `pluginmock.MockBasedRegistry`, `servicemock.MockBased{Repository,Engine,GitEngine,RepositoryState,EngineState}` (`MockBasedGitEngine` embeds `MockBasedEngine`);
  - `_test.go`: `executor.MockBased{Hooks,Logs,WriteCloser}`, `orchestrator.MockBasedFs`, `cmd.MockBasedWriter`, `plugin.MockBased{Extension,Factory,ExtensionFactory}`, `integration.MockBasedCleaner`, `builtin.MockBasedCleanable{Repository,Engine}`, `argo.MockBasedClient`, `lifecycle.MockBased{WorktreeHost,WorktreeStater,RunFinder,PendingBranch,RunRecorder}`, `expect.MockBased{Source,TriggerSource,Locator}`.
- **Commands** are tested through their sub-function, with `usecasemock.MockBasedUseCase`. A command that writes files does so through the injected `afero.Fs`, so it is tested on `MemMapFs`.
- **The vocabulary document is guarded** by its JSON Schema (`api/vocabulary/<version>/`), which the use case's output is validated against, and by the golden `testdata/sample.yaml`; a change to the format changes both.
- **The vocabulary is tested whole:** each sentence case names the method and the exact typed arguments it must receive, every method of the contracts has a sentence, and an invalid table or status never reaches the method.
- **Cleanup** is tested by behaviour: call `Cleanup` and check the calls to the service.
- **Clients without interfaces of our own:**
  - **GitLab** tests use client-go's generated gomock mocks (`gltest.NewTestClient(t)`, expectations on `tc.Mock<Service>`). Only tests import them, so gomock (`go.uber.org/mock`, a direct dependency) is not linked into the binary.
  - **GitHub and the Argo `HTTPClient`** tests serve a fake from an `http.ServeMux` through an in-process `RoundTripper` (GitHub: `newFake(t)`, routes with `f.on`/`f.handle`). There is no socket and no leftover goroutine, so it works in `synctest` bubbles, and a request no route answers fails the test.
