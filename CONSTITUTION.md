# Constitution

The rules Hecate's code follows. A change that breaks one is wrong, unless it changes this file too. What the code does and how it is laid out is in [README.md](README.md).

## Where code lives

- **P1, the first rule that matches wins:**
  1. A plugin author calls it or receives it → `plugin-sdk`, public.
  2. Host and plugin must both agree on it (the wire, the handshake, trace propagation, which Go type each parameter type delivers, how a table is read, what a legal shared value is) → `plugin-sdk`. It is public where cli must call it; otherwise it goes in `plugin-sdk/internal/...` (`wire`, `relay`).
  3. Everything else → `cli/internal`. That includes turning step text into values (capture regexps, fill modes, converters, `Resolver`, `Format`, decoders), git ref rules and all provider machinery.

  When workflow-provider plugins come, their contracts move into `plugin-sdk` by the same rule.
- **P1b, the SDK is laid out by context.** Packages used together live together; what each package is for is in the README's [Extensions and plugins](README.md#extensions-and-plugins). `pkg/` holds only libraries with no Hecate concept in them. The SDK ships no binary, so it has no `cmd/`, no root package and no mocks.
- **P1c, the client stays with the host.** The SDK ships the shared wire and the plugin's server; Hecate's client and factory live in `cli`.
- **No `cli/pkg`.** Nothing outside Hecate imports the CLI; a public library goes in `plugin-sdk/pkg` if it has no Hecate concept, or is not public at all.
- **Dependency direction:** `cli` → `plugin-sdk`, never the reverse. `cli/go.mod` commits `replace github.com/delfimarime/hecate/plugin-sdk => ../plugin-sdk`, because `go.work` is git-ignored.
- **No test dependency in any binary.** testify appears only in `_test.go` files and in `mock` packages (`**/mock/**`), so neither `hecate` nor a plugin binary links it. godog is never linked into a plugin binary. CI checks the `hecate` binary, and every non-mock `plugin-sdk` package's dependencies.

## Layering and dependencies

depguard enforces these in `cli`:

- **viper** lives only in `internal/app/config`; no other package imports it.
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

And in `plugin-sdk`:

- **Nothing imports `cli`**, and **nothing imports godog**.
- **`pkg/**`** imports no SDK package.
- **`step/**`** never imports `extension`, `protocol` or `step/expression`; **`step/expression/**`** never imports `extension` or `protocol`. `extension` and `protocol` sit above `step/expression`, which sits above `step`.
- **`internal/wire/**`** never imports `extension` or `protocol` (only `protocol/extensionpb`).
- **testify** only in `_test.go` files and `**/mock/**`.

These are not enforced by a tool, but are rules all the same:

- **godog stays out of every contract (P5).** `step.Table` and `step.DocString` are the only block models a bound function takes.
- **A child of `service` may import `service`; `service` never imports a child.** No depguard rule says so; the compiler's import-cycle rule catches it only for a child that already imports `service`.
- **Error prefixes follow the package:** `service:`, `lifecycle:`, `expect:`, `runtime:`; a provider's own errors carry its name (`gitlab:`).
- **Every filesystem access goes through `afero.Fs`**, except resolving plugin files: it reads the OS filesystem because the plugin factory executes the binaries it finds there.
- **The contracts stay apart.** `integration/service` exposes `Repository` and `Engine` separately, for providers. Only `integration/builtin` combines them (`builtin.Driver`).
- **The grammar stays in the integration root.** Only Hecate binds its sentences (`internal/integration/grammar.go`); providers implement methods and never see the grammar.

## Wiring

- **One fx option per scope.** Every scope package exposes `NewFxOptions(...) fx.Option` (`app/config`, `app/telemetry`, `engine` and its `language`/`orchestrator`/`executor`, each use case, `integration` and its `builtin`/`plugin`). `internal/app` has none: it is the base graph, run with `app.Execute`.
- **Only per-invocation input enters the graph from outside:** `config.BuildInfo`, and the `config.Option`s that the flags name, through `config.WithSources`. The other extra options of `app.Execute` are scopes (`engine`, a use case) or test decorations, never values. fx builds everything else.
- **One provider of drivers.** `builtin` provides only `newDriverFactory(cfg, hc)`: one switch on the repository kind, one on the engine kind, clients built inside it, none in the graph and none nil.
- **One client.** Every outbound call uses the graph's one `*http.Client` (`internal/app`), so every request is traced and logged. A concern reaches it only by joining the base graph's client group ([README](README.md#entry-point-and-wiring)), so neither side imports the other. A member wraps `c.Transport` (`http.DefaultTransport` when nil) and never depends on the others' order, which fx does not guarantee; wrappers whose order matters go in one member (telemetry's logs inside its span).
- **No global tracer in Hecate.** Spans come from the graph's `trace.TracerProvider`, passed to whatever records them; nothing calls `otel.Tracer` or sets OpenTelemetry's globals. A span ends with `telemetry.End(span, err)`. Only a plugin process, which has no graph, uses the globals.
- **Anonymous fx structs.** `fx.In`/`fx.Out` parameter and result types are anonymous structs, never named types.
- **Graph-level tests** swap dependencies with `fx.Decorate`: the filesystem, and the logger's `zapcore.WriteSyncer`.

## Commands and use cases

- **One cobra file per command:** `[command].go` or `[command]_[subcommand].go`, with a builder named `New<Command>Cmd`.
- **A command has only the flags it reads.** `sourceFlags` (where the configuration comes from) go on every command that reads it; `targetFlags` (what the scenarios run against) only on the commands that run them.
- **A handler and a sub-function per command:**
  - the handler (`run`, `validate`) receives the build and the extra `fx.Option`s (the configuration's sources), and calls `app.Execute` with the sub-function, adding the engine and its use case;
  - the sub-function (`runWith`, `validateWith`) receives the use case and prints its result.
- **One use-case contract:** `usecase.UseCase[R, O any]` with `Execute(ctx, R) (O, error)`. Each `internal/usecase/<name>` has its `Request`/`Result` types and a `NewUseCase` returning `usecase.UseCase[Request, *Result]`.
- **Only `cmd/main.go` exits**, and only it builds the root context (forbidigo bans `os.Exit` and `context.Background` elsewhere outside tests).

## Language and binding

- **Sentences are declared, not written as regular expressions.** Every sentence, Hecate's or a plugin's, is a `step/expression` declaration. godog receives only what it converts itself (strings and the block); typed values come from the binder.
- **No step interception.** Each bound method gets the scenario's ctx as it is. The only layer between godog and a method is the scenario's `runtime.Binder`: it fills each value's dynamic values through its resolver, decodes or converts the value to the method's parameter type, and runs the call inside the State's step scope. It neither wraps the ctx nor adds other behaviour.
- **P8, the binder delivers the type.** Methods build nothing from raw text: `{glob}` arrives as `step.Glob`, `{regexp}` as `*regexp.Regexp`, `{status}` as `service.Status`, and each table as typed rows (`[]service.Variable`, `[]service.JobRow`, `[]string`). Tables are decoded through `runtime.WithDecoder`, with the decoders registered from the integration root (`grammar.go`); `runtime` never imports `service`. A `{status}` needs no decoder: `service.Status` implements `UnmarshalText`, which `step.Convert` calls. A value goes to a defined type other than its own (a named string, a named int) only through a decoder or `UnmarshalText`, never by kind. An invalid value fails before the method runs.
- **Dynamic values are filled before the method, never by it.** No method or provider renders a template; it receives the filled, decoded value.
- **Timeouts belong to the scenario.** A method waits for as long as the scenario's ctx allows and sets no deadline of its own; the language and the configuration offer none either ([README](README.md#the-language)).
- **Contracts are shaped by behaviour, not by sentence** (`VersionIsStaged(ctx, eco, path, version)`, `WorkflowIsStartedOnBranch(ctx, variables)`).
- **Negation is explicit.** Each negated sentence has its own method (`NoJobShouldExist`, `JobLogShouldNotContain`, `JobLogShouldNotMatch`, `NoWorkflowShouldBeTriggered`); there is no negating wrapper.
- **One `sc.Step` line per sentence:** `sc.Step(b.Bind(sentenceX, fn))`. `fn` is a contract method, or a closure in the integration root that only maps arguments (`withoutVariables`, `versionIsStaged`), never logic. Binding is explicit, with no step-type abstraction.
- **godog's argument rule:** godog calls a step function with only as many arguments as the step has, so an optional table makes a second sentence bound to the same method ([README](README.md#integration-internalintegration), `grammar.go`). The form without the table goes through a closure that passes nil, never an adapter or a hook.
- **Git-only sentences are always bound,** whatever the engine, and never left undefined; what they do with an engine that cannot serve them is in the README's [language](README.md#the-language). They are declared once, in `gitBindings` (`grammar.go`: the sentence and how it binds on a `GitEngine`), which `bindToEngine` binds from, so they are the one exception to a literal `sc.Step` line each; `validate` recognises them only through `integration.GitOnly`, never a list of its own.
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

- **In-package.** Tests live in the package they test, with no `<pkg>_test` packages, so unexported code can be tested directly.
- **File-based.** `<file>_test.go` holds the tests of what `<file>.go` defines, and nothing else (`run.go` ⇒ `run_test.go`).
- **Table-driven.** One `Test<Unit>` per behaviour, with `// Arrange`, `// Act`, `// Assert` in each case and per-case mock expectations (`setup func(...)`).
- **Mocks** are testify mocks named `MockBased<Interface>`. Where one lives:
  - **used by other packages' tests:** in `<pkg>/mock` (package `mock`), imported as `<pkg>mock`;
  - **used only by its own package's tests:** in that package, as `mock_based_<interface>_test.go`;
  - **an interface of `plugin-sdk`:** `cli` mocks it in its own `_test.go` files; the SDK ships no mocks.
- **The mocks:**
  - `<pkg>/mock`: `usecasemock.MockBasedUseCase`, `executormock.MockBasedExecutor`, `orchestratormock.MockBased{Orchestrator,Discovery}`, `pluginmock.MockBasedRegistry`, `servicemock.MockBased{Repository,Engine,GitEngine,RepositoryState,EngineState}` (`MockBasedGitEngine` embeds `MockBasedEngine`);
  - `_test.go`: `executor.MockBased{Hooks,Logs,WriteCloser}`, `orchestrator.MockBasedFs`, `cmd.MockBasedWriter`, `plugin.MockBased{Extension,Factory,ExtensionFactory}`, `integration.MockBasedCleaner`, `builtin.MockBasedCleanable{Repository,Engine}`, `argo.MockBasedClient`, `lifecycle.MockBased{WorktreeHost,WorktreeStater,RunFinder,PendingBranch,RunRecorder}`, `expect.MockBased{Source,TriggerSource,Locator}`, and in `plugin-sdk`, `extension.MockBased{Extension,Factory}`.
- **Commands** are tested through their sub-function, with `usecasemock.MockBasedUseCase`.
- **The grammar is tested whole:** each sentence case names the method and the exact typed arguments it must receive, every method of the contracts has a sentence, and an invalid table or status never reaches the method.
- **Cleanup** is tested by behaviour: call `Cleanup` and check the calls to the service.
- **Clients without interfaces of our own:**
  - **GitLab** tests use client-go's generated gomock mocks (`gltest.NewTestClient(t)`, expectations on `tc.Mock<Service>`). Only tests import them, so gomock (`go.uber.org/mock`, a direct dependency) is not linked into the binary.
  - **GitHub and the Argo `HTTPClient`** tests serve a fake from an `http.ServeMux` through an in-process `RoundTripper` (GitHub: `newFake(t)`, routes with `f.on`/`f.handle`). There is no socket and no leftover goroutine, so it works in `synctest` bubbles, and a request no route answers fails the test.

## Code style

- **No compile-time interface assertions** (`var _ I = (*t)(nil)`).
- **Minimal comments.** Write one only where the code is not self-explanatory, especially for side effects, ordering and shared state. Do not restate what a name already says.
- **No exports without an outside user,** except the parameter types of exported functions.

## Tooling and CI

- **Pinned tools:** golangci-lint, trivy, buf and its generators (via `go run`) are pinned to the versions in the README's [Commands](README.md#commands); the lint target refuses another golangci-lint.
- **Linters, in both modules:** the standard set plus depguard, errorlint, forbidigo, gocognit (15) and wrapcheck (errors of Hecate's own modules and gRPC status errors are not wrapped).
- **Generated code is committed:** the protobuf code from `make plugin-sdk/proto`, which CI regenerates and diffs.
- **`go.mod` and `go.sum` are tidy** in every module, `integration-test` included, although CI checks only the modules the README's [CI](README.md#ci) says it does.
- **GitHub Actions are pinned by SHA.**
- **Shared VS Code settings are versioned on purpose:** `.vscode/{settings,tasks,launch,extensions}.json` are un-ignored. Everything else under `.vscode/`, and all of `.idea/`, is ignored.
