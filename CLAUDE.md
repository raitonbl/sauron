# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project

Hecate is a CLI that tests CI/CD workflows (GitHub, GitLab, Argo Workflows) with scenarios written in a closed Gherkin vocabulary. The product specification is the claude.ai doc "Hecate: product specification" (https://claude.ai/artifact/UENjj4ZPWKSWyMqBXUKQyJ). The engine is a skeleton that answers "not implemented"; the GitLab and GitHub providers implement every repository and engine sentence, and the Argo Workflows provider every engine sentence, but none is wired into the engine yet.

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
  - Test doubles are testify mocks, `MockBased<Interface>` in a regular `mock_based_<interface>.go` file beside the interface they mock (`usecase.MockBasedUseCase`, `executor.MockBased{Executor,Logs,Hooks}`, `orchestrator.MockBased{Orchestrator,Discovery}`, `argo.MockBasedClient`), so tests of any package can use them. A mock of a foreign interface lives in a `mock_based_<interface>_test.go` file of the one package that needs it (`orchestrator.MockBasedFs`, `executor.MockBasedWriteCloser`, `cmd.MockBasedWriter`). depguard allows testify only in tests and `mock_based_*.go`; testify is therefore linked into the binary and listed in the SBOM. `make cover` leaves the `mock_based_*` files out of the total.
  - Two exceptions, for clients without interfaces of our own:
    - The GitLab provider (`internal/engine/builtin/gitlab`) holds the client-go `*gl.Client`, whose services are interfaces, and its tests use client-go's own gomock mocks (`gltest.NewTestClient(t)` from `gitlab.com/gitlab-org/api/client-go/testing`, expectations on `tc.Mock<Service>`). They are generated upstream and follow client-go's signatures; only tests import them, so gomock (`go.uber.org/mock`, a direct dependency in `go.mod`) is not linked into the binary.
    - The GitHub provider (`internal/engine/builtin/github`) holds go-github's `*gh.Client` (`github.com/google/go-github/v93`), whose services are concrete. Its tests serve a fake GitHub from an `http.ServeMux` through an in-process `RoundTripper` (`newFake(t)`, routes with `f.on`/`f.handle`): no socket and no goroutine left behind, so it works in `synctest` bubbles, and a request no route answers fails the test.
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
  - `pkg/workflow` is the contract of what a scenario drives, one file per role:
    - `Repository` (`repository.go`): the one Git host (GitLab or GitHub) of the configuration: the project, the branch in context (created lazily), the merge request, staged changes, and the Git events (`When a commit is pushed`, `When a merge request is opened into`).
    - `Engine` (`engine.go`): runs workflows: `using workflow`, `started on the branch`/`on the commit`, job triggers and every expectation; `Not()` returns `NegatedEngine`. `GitEngine` embeds it for the repository's own CI (`$ref: repository`): `started on the merge request`, `a workflow should be triggered`, and `NotGit()` for `NegatedGitEngine` (Go cannot narrow `Not()`'s result). Argo Workflows is a plain `Engine`.
    - `plugin.State` (`pkg/plugin/state.go`): what a scenario's repository and engine share, `Set`/`Get` plus `WithGitRef`/`GitRef`. The repository records a `GitRef` (branch, commit, merge request, last Git event and its time); the engine reads it. `workflow.NewState()` (`memory_based_state.go`) is the in-memory one.
    - `sentences.go` holds the godog regular expression of every method (`Sentence*`); `the workflow engine "<name>"` is Hecate's own, in no interface. `tables.go` and `status.go` hold the tables and the status model; `ReadParameters`/`ReadArtifacts` in `tables.go` read the sentence tables for every provider.
  - `pkg/{extension,plugin}` holds the extension contract and the go-plugin handshake.
  - `pkg/kit` holds helpers for any provider, built-in or plugin, so it stays public:
    - `table.Read` reads a sentence table by its header; `pattern` checks and matches the language's globs and names branches from them; `watch.Until` polls until a condition or the ctx deadline.
    - `expect.Expectations` implements every workflow and job expectation (status, duration, the jobs table, existence, logs, negation) on top of an `expect.Source` that a provider implements (`Require`, `Run`, `Jobs`, `Log`, `Match`), in the provider-neutral `expect.Run`/`expect.Job` model, so providers differ only in how they read. A provider without some statuses or stages says so with `expect.WithoutStatuses`/`expect.WithoutStages`; `AwaitArtifacts`/`ArtifactNames` serve the workflow artifact sentences; `expect.Job.Key` carries a non-numeric ID (Argo's node IDs). `UserTriggersJob` waits until the named jobs are WAITING and hands them to the source when it is an `expect.Trigger` (GitLab plays, GitHub approves, Argo sets outputs and resumes); `expect.WithoutTriggerParameters` rejects parameters at once (GitHub).
    - `runs.Tracker[ID, T]` follows the run the expectations refer to, generic over the run ID (`int64` for GitLab/GitHub, the workflow name for Argo): `using workflow` and `Selects`, `Started` (a run an action returned), `Expect` (one to find later), `Require`/`Current`/`Known`, and `a workflow should be triggered`. A provider gives it a `runs.Recorder` (`Require`, `Record` for cleanup) or, for a Git engine, a `runs.Finder` that also turns a recorded Git event into a trigger `T` and lists the candidate runs (`Trigger`, `Find`); without a Finder, Git events start no run. `Tracker.One(names)` picks the one workflow a start could start (GitHub's active workflow files, Argo's templates: `ErrNoWorkflowMatches`, `ErrAmbiguousWorkflow`). The start rules: `StartBranch(tree, defaultBranch)` (the recorded branch, else the default once no new branch is pending; Argo passes neither and gets `ErrNoBranch`), `StartCommit()` and `CheckHead` (`ErrCommitNotHead`). A provider's engine embeds `runs.Core[ID, T]`, the `expect.Expectations` and the `Tracker` together, so `Not`/`NotGit` negate both at once (`Core.Negated`, `IsNegated`).
    - `worktree.Worktree` is the repository-side twin: every repository sentence but `Project` (the branch in context, created lazily; the merge request; staging and the ecosystem editors; the one commit; the recorded `GitRef`) on top of a `worktree.Host` (`Require`, `BranchExists`, `MergeRequest`, `OpenMergeRequest`, `Read`, `Commit`), plus an optional `worktree.Stater` for hosts that guard each file, such as GitLab. A repository embeds it; its engine asks it `RequireBranchCreated()`.
    - `ecosystem` holds the manifest editors, each an `ecosystem.Editor`: `NPMVersion` (package.json), `MavenVersion` (pom.xml), `GoVersion`/`GoToolchain` (go.mod). Each changes one version and leaves the rest of the file unchanged. A new ecosystem (Gradle, pyproject) is a new editor there.
  - `internal/engine/builtin/<provider>` holds the built-ins (GitLab, GitHub, Argo Workflows), compiled in and run in process; external providers and extensions run over HashiCorp go-plugin, against `pkg/`. depguard keeps providers from importing cobra, `internal/cmd`, `internal/usecase` or `internal/engine`, and `pkg/` from importing `internal/`. Files are named by role without the package prefix; `<provider>.go` is the entry file. Each Git provider splits by role: `repository_*.go` (`Repository`, `NewRepository(client, state)`, embedding `worktree.Worktree` over its `host`) and `engine_*.go` (`Engine`, from `Repository.Engine()`, embedding `runs.Core` read through its `source` and `finder`), sharing one client, the `plugin.State`, and a private `State` of the provider's objects. What a provider cannot do is an `ErrUnsupported` error, as the specification's Service support tab lists (GitHub: no stage, no job artifacts, no start on a pull request, approvals without parameters; GitLab: no workflow artifacts, no parameters on Git actions; Argo: no stage, no `CANCELED`).
  - The Argo provider (`internal/engine/builtin/argo`) is an engine only (`NewEngine(client, state, refParameter)`): it submits a WorkflowTemplate with the branch or commit SHA the repository recorded in `refParameter`. It reaches the Argo Server's REST API through its own `argo.Client` interface (the Go SDK would pull in Kubernetes): the engine is tested with `MockBasedClient`, and `HTTPClient` against an in-process fake server, like the GitHub provider's. Steps are the nodes that run (pods, suspends, retries), a suspend with no duration is a MANUAL step, and logs come from the step's pod, named as Argo names it (`podname.go`).
  - The configuration names exactly one `repository` (`kind` gitlab|github, `url`, `token`; overridden by `--repository-{kind,url,token}` and `HECATE_REPOSITORY_*`) and the `engines` by name: `$ref: repository` for the repository's CI, or `kind: argo-workflows` with its required `url`, `namespace` and `refParameter` and an optional `token`; an unknown key is rejected. `config.Configuration.validate` checks their shape when loading.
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

To run a single test: `cd cli && go test -race -run 'TestUseCaseExecute$' ./internal/usecase/run/`.

## CI

`.github/workflows/ci.yaml` filters changed paths and calls `cli.yaml` (lint, tidy check, test, build, then a CycloneDX SBOM of the binary) and `integration-test.yaml` (builds the CLI, then runs the integration tests). A change to `cli/` also runs the integration tests. Actions are pinned by SHA.

## Conventions

- The user's skills and agents under `~/.claude/` apply here. This is a personal project, so the `golang-personal-*` skills apply along with the unqualified base skills. A project-level `.claude/` would override them.
- Shared IDE settings are deliberately kept in version control: `.idea/codeStyles`, `.idea/runConfigurations` and `.vscode/{settings,tasks,launch,extensions}.json` are un-ignored. Everything else under `.idea/` and `.vscode/` is ignored.
