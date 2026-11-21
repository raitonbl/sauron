# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project

Hecate is a CLI that tests CI/CD workflows (GitHub, GitLab, Argo Workflows) with scenarios written in a closed Gherkin vocabulary. The product specification is the claude.ai doc "Hecate: product specification" (https://claude.ai/artifact/UENjj4ZPWKSWyMqBXUKQyJ). The engine is a skeleton that answers "not implemented"; the GitLab adapter implements every sentence but is not yet wired into the engine.

## Layout

A monorepo of two independent Go 1.27 modules (no `go.work`; it is git-ignored, create one locally if your IDE needs it):

- `cli/` (`github.com/delfimarime/hecate/cli`) is the binary.
  - `cmd/main.go` holds `AppName`/`AppVersion`/`AppHash`, set with `-ldflags`. `AppName` also sets the viper environment prefix in upper case (`hecate` ⇒ `HECATE_*`).
  - `internal/config` loads `Configuration`. Its sources are named with `config.Option` (`WithFile`, `WithOverrides`); viper is an internal detail and never leaves the package; depguard forbids viper everywhere else.
  - Dependencies are wired with uber/fx. Every scope package exposes `NewFxOptions(...) fx.Option` (`config`, `engine`, `usecase/run`, `usecase/validate`).
    - Only per-invocation input enters the graph from outside: `config.BuildInfo` and the `config.Option`s that `--config`/`--set` name.
    - fx builds everything else: `afero.Fs` (`afero.NewOsFs`), `config.Configuration`, the logger, the engine and the use cases. The configuration is always decoded, so a bad `--config` fails every command.
    - `internal/telemetry` provides a `*zap.Logger` with the ECS encoder (`go.elastic.co/ecszap`). It writes to stderr (stdout is the command's output), is tagged with `service.name`/`service.version`, and its level comes from `log.level` (default `info`, env `HECATE_LOG_LEVEL`).
    - The same logger is fx's event logger, logging fx events at debug. Tests replace the `zapcore.WriteSyncer` with `fx.Decorate`.
    - `internal/cmd/fx.go` composes the graph. `Execute[T]` and `Invoke[T, R]` create the fx application, start it, call a function with the use case `T` (returning its response `R` for `Invoke`) and stop it, even on failure. A constructor that fails is reported by its own error (`dig.RootCause`). Tests swap the filesystem with `fx.Decorate`.
  - `internal/cmd` has one cobra file per command (`[command].go`, `[command]_[subcommand].go`), with builders named `New<Command>Cmd`. Each command has two functions:
    - a handler (`run`, `validate`) that receives the graph as an `fx.Option` and calls `Execute` with the sub-function;
    - a sub-function (`runWith`, `validateWith`) that receives the use case and prints its result. Tests drive the sub-function with `usecase.MockBasedUseCase`.
  - Test doubles are testify mocks, `MockBased<Interface>` in a regular `mock_based_<interface>.go` file beside the interface they mock (`usecase.MockBasedUseCase`, `executor.MockBased{Executor,Logs,Hooks}`, `orchestrator.MockBased{Orchestrator,Discovery}`), so tests of any package can use them. A mock of a foreign interface lives in a `mock_based_<interface>_test.go` file of the one package that needs it (`orchestrator.MockBasedFs`, `executor.MockBasedWriteCloser`, `cmd.MockBasedWriter`). depguard allows testify only in tests and `mock_based_*.go`; testify is therefore linked into the binary and listed in the SBOM. `make cover` leaves the `mock_based_*` files out of the total.
  - One exception: the GitLab adapter (`pkg/builtin/workflow/gitlab`) holds the client-go `*gl.Client`, whose services are interfaces, and its tests use client-go's own gomock mocks (`gltest.NewTestClient(t)` from `gitlab.com/gitlab-org/api/client-go/testing`, expectations on `tc.Mock<Service>`). They are generated upstream and follow client-go's signatures; only tests import them, so gomock (`go.uber.org/mock`, a direct dependency in `go.mod`) is not linked into the binary.
  - Tests live in the package they test (no `<pkg>_test` packages), so unexported functions can be tested directly.
  - Tests are file-based: `<file>_test.go` holds the tests of what `<file>.go` defines (`run.go` ⇒ `run_test.go`, `fx.go` ⇒ `fx_test.go`), and nothing else.
  - Tests are table-driven, one `Test<Unit>` per behaviour, with `// Arrange`, `// Act`, `// Assert` in each case and per-case mock expectations (`setup func(...)`).
  - `internal/usecase` defines the one contract, `UseCase[R, O any]` with `Execute(ctx, R) (O, error)`. Each `internal/usecase/<name>` has its `Request`/`Result` types and a `NewUseCase` that returns `usecase.UseCase[Request, *Result]`. Use cases never import cobra, pflag, viper or `internal/cmd`; depguard enforces this.
  - No compile-time interface assertions (`var _ I = (*t)(nil)`).
  - `internal/engine` composes the orchestrator and the executor (`engine.NewFxOptions`).
    - `internal/engine/orchestrator` decides how paths run. A `Discovery` (`NewDiscovery(fs)`, provided by fx) resolves them into units (`orchestrator.Unit`: a book or a feature file, with the book rules below); `Run` parses every feature before anything runs, writes the scenario logs, and hands each unit to the executor as one execution. The validate use case is given the same `orchestrator.Discovery`.
    - `internal/engine/executor` runs a collection of `language.Feature`s as one Gherkin execution on `cucumber/godog`, with the execution's hooks (before/after scenario and step), logs and concurrency (`execution.concurrency` scenarios at once, default 1). It knows nothing of books. With no vocabulary yet, every step is undefined and every scenario errors with `executor.ErrNotImplemented`.
    - `internal/engine/language` is the Gherkin model only: it parses `.feature`/`.gherkin` files with `cucumber/gherkin`. A `language.Feature` is a file's contents and its gherkin pickles; a `language.Scenario` is a `*messages.Pickle` plus its `Source` (book and path). There is no hand-written copy of the Gherkin model.
  - The run use case hands its request to the orchestrator; the validate use case parses through `language` directly.
  - Units of test: a path is either a **book** or a **feature file**.
    - A book is a directory. Its feature files at the root and directly inside each immediate subdirectory form one unit; deeper directories are ignored. A book passes or fails as a whole, and its logs go to `<dir>/<book>/[<subdir>/]<feature>/<scenario>.log`.
    - A feature file given directly is a unit on its own, logged to `<dir>/<feature>/<scenario>.log`.
  - `pkg/sdk/{workflow,extension,plugin,scenario}` holds the public contracts: the common workflow service definition, the extension contract (`Describe` returns each Gherkin expression and its operation), the go-plugin handshake, and the vocabulary. `scenario.Scenario` has one method per sentence of the language reference, registered with godog by method value (`s.JobLogShouldContain`), a new value per scenario; `Not()` returns the `Negation` of the sentences that have a negated form. Patterns are godog regular expressions.
  - `pkg/sdk/plugin/{watch,table,manifest}` holds helpers for any adapter: `watch.Until` polls until a condition or the ctx deadline; `table.Read` reads a sentence table by its header; `manifest` edits the version in a package.json, a pom.xml or a go.mod and leaves the rest of the file unchanged.
  - `pkg/builtin/{workflow,extension}` holds the built-ins, compiled in and run in process. External adapters and extensions run over HashiCorp go-plugin.
  - Every filesystem access goes through `afero.Fs`.
- `integration-test/` (`github.com/delfimarime/hecate/integration-test`) runs the built binary against its fixtures: `testdata/book/<name>/` holds books (a book is a folder of many feature files) and `testdata/singleton/` holds single feature files such as `broken.feature`. It will run against the public GitHub service; that setup is still to do.

## Commands

Run them from the repo root; the root `Makefile` delegates to `<component>/Makefile`.

```sh
make cli/build              # bin/hecate with ldflags (package.json version + VERSION_SUFFIX, git hash)
make cli/test               # go test -race ./...
make cli/cover              # coverage profile + total
make cli/lint               # golangci-lint 2.14.0 (pinned; the target refuses another version)
make cli/sbom               # CycloneDX SBOM of the Linux binary in cli/sbom/ (trivy 0.76.2, pinned)
make integration-test/test  # needs make cli/build first, or HECATE_BINARY=<path>
```

To run a single test: `cd cli && go test -race -run 'TestUseCaseRunBookAndFeature$' ./internal/usecase/run/`.

## CI

`.github/workflows/ci.yaml` filters changed paths and calls `cli.yaml` (lint, tidy check, test, build, then a CycloneDX SBOM of the binary) and `integration-test.yaml` (builds the CLI, then runs the integration tests). A change to `cli/` also runs the integration tests. Actions are pinned by SHA.

## Conventions

- The user's skills and agents under `~/.claude/` apply here. This is a personal project, so the `golang-personal-*` skills apply along with the unqualified base skills. A project-level `.claude/` would override them.
- Shared IDE settings are deliberately kept in version control: `.idea/codeStyles`, `.idea/runConfigurations` and `.vscode/{settings,tasks,launch,extensions}.json` are un-ignored. Everything else under `.idea/` and `.vscode/` is ignored.
