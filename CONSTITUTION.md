# Constitution

The rules Hecate's code follows. A change that breaks one is wrong, unless it changes this file too. What the code does and how it is laid out is in [README.md](README.md).

## Layering and dependencies

depguard enforces these:

- **viper** lives only in `internal/app/config`; no other package imports it.
- **The application's core** (`internal/app/...`) never imports cobra, `internal/cmd`, `internal/usecase`, `internal/engine` or `internal/integration`. Only `internal/cmd` imports `internal/app` itself; everything else takes what it provides by injection.
- **Use cases** (`internal/usecase/...`) never import cobra, pflag, viper or `internal/cmd`.
- **Integration:** nothing under `internal/integration` imports cobra, `internal/cmd`, `internal/usecase` or `internal/engine`.
- **`pkg/`** never imports `internal/`.
- **testify** is allowed only in tests and in `mock_based_*.go`. It is therefore linked into the binary and listed in the SBOM.

These are not enforced by a tool, but are rules all the same:

- **Every filesystem access goes through `afero.Fs`**, except resolving plugin files: it reads the OS filesystem because the plugin factory executes the binaries it finds there.
- **The public contracts stay apart.** `pkg/workflow` exposes `Repository` and `Engine` separately, for providers. Only `internal/integration` combines them (`builtin.Driver`).
- **The grammar stays internal.** Only Hecate binds sentences (`internal/integration/grammar.go`); `pkg/` holds no grammar.
- **`pkg/kit` holds what any provider, built-in or plugin, may reuse**, so it stays public.

## Wiring

- **One fx option per scope.** Every scope package exposes `NewFxOptions(...) fx.Option` (`app/config`, `app/telemetry`, `engine` and its `orchestrator`/`executor`, each use case, `integration` and its `builtin`/`plugin`). `internal/app` has none: it is the base graph, run with `app.Execute`/`app.Invoke`.
- **Only per-invocation input enters the graph from outside:** `config.BuildInfo`, and the `config.Option`s that the flags name, through `config.WithSources`. The other extra options of `app.Execute`/`app.Invoke` are scopes (`engine`, a use case) or test decorations, never values. fx builds everything else.
- **One client.** Every outbound call uses the graph's one `*http.Client` (`internal/app`), so every request is traced and logged. A concern reaches it only as a member of the `http.client` value group, a plain `func(*http.Client)`, so neither side imports the other. A member wraps `c.Transport` (`http.DefaultTransport` when nil) and never depends on the others' order, which fx does not guarantee; wrappers whose order matters go in one member (telemetry's logs inside its span). The client has no timeout; the request's ctx bounds it.
- **No global tracer in Hecate.** Spans come from the graph's `trace.TracerProvider`, passed to whatever records them; nothing calls `otel.Tracer` or sets OpenTelemetry's globals. Only a plugin process, which has no graph, uses the globals.
- **Anonymous fx structs.** `fx.In`/`fx.Out` parameter and result types are anonymous structs, never named types.
- **Graph-level tests** swap dependencies with `fx.Decorate`: the filesystem, and the logger's `zapcore.WriteSyncer`.

## Commands and use cases

- **One cobra file per command:** `[command].go` or `[command]_[subcommand].go`, with a builder named `New<Command>Cmd`.
- **A handler and a sub-function per command:**
  - the handler (`run`, `validate`) receives the build and the extra `fx.Option`s (the configuration's sources), and calls `app.Execute`/`app.Invoke` with the sub-function, adding the engine and its use case;
  - the sub-function (`runWith`, `validateWith`) receives the use case and prints its result.
- **One use-case contract:** `usecase.UseCase[R, O any]` with `Execute(ctx, R) (O, error)`. Each `internal/usecase/<name>` has its `Request`/`Result` types and a `NewUseCase` returning `usecase.UseCase[Request, *Result]`.

## Language and binding

- **No step interception.** Each bound method gets the scenario's ctx as it is. The only layer between godog and a method is the scenario's `notation.Binder`: it fills each value's dynamic values through its resolver, converts the value to the method's parameter type, and runs the call inside the State's step scope. It neither wraps the ctx nor adds other behaviour.
- **Dynamic values are filled before the method, never by it.** No method or provider renders a template; it receives the filled, converted value.
- **Timeouts belong to the scenario.** There is no `within`, and no per-job or per-workflow timeout in the configuration. A method waits for as long as the scenario's ctx allows.
- **godog's argument rule:** godog calls a step function with only as many arguments as the step has. An optional table is therefore two sentences in the grammar (`Sentence<X>` and `Sentence<X>WithVariables`), each bound to its own method (`<X>` and `<X>WithVariables`), never an adapter or a hook.
- **Sentences are declared, not written as regular expressions.** Every sentence, Hecate's or a plugin's, uses the placeholder notation (`pkg/kit/notation`). godog receives only what it converts itself (strings and the block); typed values come from the notation.
- **One `sc.Step` line per sentence:** `sc.Step(b.Bind(SentenceX, method))`. Binding is explicit, with no step-type abstraction.
- **Git-only sentences are always bound.** With an engine that is not a `GitEngine`, they fail with `integration.ErrNotGitEngine` rather than being left undefined.

## Providers

- **Files are named by role,** without the package prefix; `<provider>.go` is the entry file. Git providers split into `repository_*.go` (the `Repository`) and `engine_*.go` (the `CI`).
- **Unsupported is an error.** What a provider cannot do returns its `ErrUnsupported`, matching the specification's Service support tab.
- **One state per scenario.** A provider value belongs to one scenario; scenarios never share state.
- **The State changes only while a step runs.** It is sealed between steps, and a write then fails with `plugin.ErrStateSealed`; nothing writes to it from a goroutine that outlives its step. A plugin changes it only through the changes its response carries, applied before the step ends.
- **Each role sees only its part of the State:** a repository gets `plugin.RepositoryState` (only it records the `GitRef`), an engine `plugin.EngineState` (only it records the `Workflow`), the repository's own CI `plugin.CIState`. Its one implementation is `internal/integration/state`.
- **Sentences return the context they were given,** because godog refuses a nil one.

## Tests

- **In-package.** Tests live in the package they test, with no `<pkg>_test` packages, so unexported code can be tested directly.
- **File-based.** `<file>_test.go` holds the tests of what `<file>.go` defines, and nothing else (`run.go` ⇒ `run_test.go`).
- **Table-driven.** One `Test<Unit>` per behaviour, with `// Arrange`, `// Act`, `// Assert` in each case and per-case mock expectations (`setup func(...)`).
- **Mocks of our own interfaces** are testify mocks named `MockBased<Interface>`, in a regular `mock_based_<interface>.go` file beside the interface, so any package's tests can use them. Examples:
  - `usecase.MockBasedUseCase`;
  - `executor.MockBased{Executor,Logs,Hooks}`;
  - `orchestrator.MockBased{Orchestrator,Discovery}`;
  - `argo.MockBasedClient`;
  - `workflow.MockBased{Repository,Engine,GitEngine,NegatedEngine,NegatedGitEngine}` and their factories;
  - `plugin.MockBased{Registry,ExtensionFactory,Extension}` (`internal/integration/plugin`);
  - `plugin.MockBased{Values,RepositoryState,EngineState}` (`pkg/plugin`), which `pkg/kit` tests use, since they cannot import the State.
- **Mocks of foreign interfaces** go in a `mock_based_<interface>_test.go` file of the one package that needs them (`orchestrator.MockBasedFs`, `executor.MockBasedWriteCloser`, `cmd.MockBasedWriter`).
- **Commands** are tested through their sub-function, with `usecase.MockBasedUseCase`.
- **Clients without interfaces of our own:**
  - **GitLab** tests use client-go's generated gomock mocks (`gltest.NewTestClient(t)`, expectations on `tc.Mock<Service>`). Only tests import them, so gomock (`go.uber.org/mock`, a direct dependency) is not linked into the binary.
  - **GitHub and the Argo `HTTPClient`** tests serve a fake from an `http.ServeMux` through an in-process `RoundTripper` (GitHub: `newFake(t)`, routes with `f.on`/`f.handle`). There is no socket and no leftover goroutine, so it works in `synctest` bubbles, and a request no route answers fails the test.

## Code style

- **No compile-time interface assertions** (`var _ I = (*t)(nil)`).
- **Minimal comments.** Write one only where the code is not self-explanatory, especially for side effects, ordering and shared state. Do not restate what a name already says.

## Tooling and CI

- **Pinned tools:** golangci-lint 2.14.0 (the target refuses another version), trivy 0.76.2, buf 1.50.0 and its generators (via `go run`).
- **Generated code is committed:** the protobuf code from `make cli/proto`.
- **GitHub Actions are pinned by SHA.**
- **Shared IDE settings are versioned on purpose:** `.idea/codeStyles`, `.idea/runConfigurations` and `.vscode/{settings,tasks,launch,extensions}.json` are un-ignored. Everything else under `.idea/` and `.vscode/` is ignored.
