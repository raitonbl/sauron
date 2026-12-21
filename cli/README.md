# Sauron CLI

The `sauron` binary (`github.com/raitonbl/sauron/cli`). What Sauron is and the other modules: the root [README](../README.md); this module's rules: [CONSTITUTION.md](CONSTITUTION.md).

## Layout

- `cmd/main.go` is the entry point. Everything else is under `internal/`, the application core and three modules (see [Architecture](#architecture)), and `pkg/`, four libraries that import nothing of Sauron: `pkg/event` (the event bus), `pkg/fs` (file helpers), `pkg/procgroup` (the steps' process groups) and `pkg/browser` (opens the system's browser).
- `api/<kind>/<version>/` holds the JSON Schemas of the documents the CLI writes or reads: the [vocabulary document](https://raitonbl.github.io/sauron/reference/vocabulary-document/) (`vocabulary`), the documents of `sauron export commands` and `sauron export configuration` (`commands`, `configuration-keys`), and a project's index and values file (`project`), one directory per `apiVersion`. `api/web/v1/openapi.yaml` is the web API's OpenAPI 3.1 contract, written by hand; `internal/console/server/rest`'s tests validate it and every REST golden against it. The documentation site's build publishes `api/` as it is, so each schema is served at its `$id`.
- It builds against the sibling `plugin-sdk/` (`replace` in `go.mod`), so `go install …/cli/cmd@version` does not work; `make cli/build` is the build.

## Commands

Run them from the repo root (the root `Makefile` delegates to `cli/Makefile`):

```sh
make cli/build              # bin/sauron with ldflags (package.json version + VERSION_SUFFIX, git hash); builds the web bundle first (make webapp/build; needs Bun) and fails when it is missing
make cli/serve              # make cli/build, then bin/sauron serve, which serves the web app; CONFIGURATION_FILE=<path> is passed as --config and SAURON_HOME=<path> as that variable (a relative path is read from the repo root)
make cli/compile            # bin/sauron without the web app (the placeholder page); no Bun needed
make cli/test               # go test -race ./...
make cli/cover              # coverage profile + total (mock packages are left out)
make cli/lint               # golangci-lint at GOLANGCI_LINT_VERSION
make cli/dist               # bin/<GOOS>_<GOARCH>/sauron for one platform (the host's by default); static, no cgo; builds the web bundle first, as build does
make cli/sbom               # CycloneDX SBOM of that platform's binary in cli/sbom/ (trivy at TRIVY_VERSION); fails when it lists no Go module
make cli/scan               # that SBOM scanned by trivy; fails on a HIGH or CRITICAL vulnerability, but for the exceptions of the root .trivyignore.yaml
make cli/release-assets     # cli/release/: every bin/<GOOS>_<GOARCH>/sauron renamed sauron-<VERSION>-<GOOS>_<GOARCH>, that VERSION's SBOMs, the docs' skill zip and SHA256SUMS
```

`go build` or `go install` yields a binary whose web app is the placeholder page, so a release comes from `make cli/build` or `make cli/dist`.

To run a single test: `cd cli && go test -race -run 'TestRunUseCaseExecute$' ./internal/execution/usecase/`.

Benchmarks sit beside the code they measure (`*_bench_test.go`). There is no Make target; how to run and compare them is the root [CONSTITUTION](../CONSTITUTION.md#ii-performance)'s:

```sh
cd cli && go test -run '^$' -bench . -benchmem -count 10 ./internal/execution/service/... ./internal/execution/usecase/ ./internal/app/telemetry/ | tee new.txt
go run golang.org/x/perf/cmd/benchstat@v0.0.0-20261117185222-4febdb082b2c old.txt new.txt
```

## Using Sauron

How to use the `sauron` binary is on the documentation site, one page per topic:

| Topic | Page |
|---|---|
| Commands and flags, with signals and exit statuses | [Commands](https://raitonbl.github.io/sauron/reference/commands/) |
| Units of test | [Units of test](https://raitonbl.github.io/sauron/concepts/units-of-test/) |
| Report directory | [Report directory](https://raitonbl.github.io/sauron/reference/report-directory/) |
| Configuration, the home, a project's index and values file | [Configuration](https://raitonbl.github.io/sauron/reference/configuration/#configuration) |
| The language | [The language](https://raitonbl.github.io/sauron/reference/language/#the-language) |
| The vocabulary (the command) | [Commands](https://raitonbl.github.io/sauron/reference/commands/#the-vocabulary) |
| The vocabulary document | [Vocabulary document](https://raitonbl.github.io/sauron/reference/vocabulary-document/) |
| Telemetry | [Telemetry](https://raitonbl.github.io/sauron/reference/telemetry/) |
| The web app | [Web app](https://raitonbl.github.io/sauron/concepts/web-app/) |

## Architecture

All paths below are under `cli/`. How the modules fit together, the flows and the pool tree are in the root [ARCHITECTURE.md](../ARCHITECTURE.md#inside-the-cli); what may import what is in [CONSTITUTION.md, pillar V](CONSTITUTION.md#v-architecture-and-dependency-management). This section says what each package owns and the invariants a reader would not guess from the code.

### Entry point and wiring

- **`cmd/main.go`** holds `AppName`, `AppVersion` and `AppHash`, set with `-ldflags`; `AppName` also sets the environment prefix. It builds the root context and turns SIGINT and SIGTERM into it with `escalatingSignals` (`signals.go`), which handles signals for the life of the process: `escalate` alone decides what a signal does, from the activity the command publishes in the shared `cmd.ProcessState` (idle, where a first signal cancels, or serving, where it stops the server). `exit.go` maps the command's error to the exit status and kills the steps' process groups before any non-zero exit, so no step outlives the process.
- **`internal/app`** is the core every invocation shares. Its base graph (`app.NewFxOption`) holds the build, the loaded configuration (supplied, never loaded by the graph), its one secret mask, telemetry, the one `*http.Client` (no timeout of its own: the request's ctx bounds it) and the pool tree. A graph given `app.WithPondPools` builds no pool and runs on the tree another graph built, which outlives it.
- **`internal/app/config`** loads the `Configuration` from a file, the environment, `--set` and the flags. `Load` checks the structure only: the file's `spec` is decoded strictly, while environment and `--set` text goes through a weak decode that parses text to the field's type; what a command needs beyond the structure (an engine, credentials) is a `config.Requirement` it declares. The environment is read once, here: the home (`SAURON_HOME`), the host's tool files (`HostFiles`), and every plugin variable, which only the plugin host resolves, since only it knows the schemas. `Configuration.Public()` and `PublicWithEmpty()` are the credential-free views the report and the templates see. `SecretMask` holds the configuration's credentials; it is copy-on-write (`Mask` takes no lock; `Add` rebuilds the replacer), so a text masked before an `Add` is not masked again. `custom_type.go` is the JSON Schema subset of a custom type, and `ReadIndex` reads a project's index against the configuration's types.
- **`internal/app/telemetry`** provides the ECS logger, the tracer provider and the graph's one `trace.Tracer`. The provider is a no-op unless the graph is executed with `app.WithTracing()`, which only `run` and each execution do. With it, every span and log line of a trace goes to the `traces.jsonl` and `logs.jsonl` of the folder its trace is routed to (`TraceFileRouter`), masked; a file error never reaches stderr through the logger, but is kept and returned by the router's next `Open` or `Close`, so it fails the run. There is no network exporter. The user-facing side: [Telemetry](https://raitonbl.github.io/sauron/reference/telemetry/).
- **`internal/cmd`** is the one composition root. `newFxOption` (`fx.go`) builds every command's graph from the modules' entry points (`execution.NewFxOption`, and in the server's graph `project.NewFxOption` and `console.NewFxOption`); its graph options carry only what cannot coexist or must be built: the plugins' mode (`withPlugins`), the process's step groups (`withStepGroups`) and the server's pieces (`asServer`, which also replaces the runner with `executionRunner` and adds the store; `asStdioServer`, the same without the store, for `mcp`). `execute` (`execute.go`) creates the application on the base graph, starts it, calls the command's sub-function and stops it, even on failure, within 15 s; it returns the error through the graph's mask.

### Commands and use cases

- **`internal/cmd`'s commands** are one cobra file each (`cmd_<command>.go`). A command loads its configuration with `configFlags.load` before any graph exists, so a load failure prints one line and no fx event log, and hands it to a handler that calls `execute` with a sub-function (`runWith`, `validateWith`, `serveWith`, `serveMCPWith`, …), which prints the use case's result. `drain.go` publishes the activity the signal handler reads; only `serve` publishes serving, so a first signal cancels every other command, a run included. `errors.go` marks an error with its kind (`asFailure`, `asErrored`, `asCancelled`), and `KindOf` reads it, with `client`'s unreachable and API errors, for `cmd/exit.go`: an unmarked error is a usage error (64). A use case's refusal stays a failure (1) even when marked errored. `run` maps its outcome with `outcomeError`: failed is 1, errored 2, cancelled 3.
  - `client` is the web API's client: `client.New` takes the graph's `*http.Client` and accepts only `http://127.0.0.1:<port>` or `http://localhost:<port>`, the hosts the security chain lets in; an unreachable server is `*client.UnreachableError` (69), and an error answer `*client.APIError`. `flags_server.go` binds `--server`, by default `127.0.0.1` at `web.port`, and refuses a bad address before any graph exists. `components` holds the output layer the commands that print resources share: tables, `-o name|json|yaml`, the state words and their colours.
  - `get`, `describe` and `config view` read the web API (`cmd_get.go`, `cmd_describe.go`, `cmd_config.go`): `readFlags.run` (`cmd_read.go`) refuses a bad `-o` or `--server`, loads the configuration for the server's port, and calls the read with the API client on the graph's one HTTP client; `runRead` is the same for a read that needs more of the graph, as `config view` takes the configuration use case to answer when no server does. `selectors.go` holds `-l`, `-t` and the name lookups: an execution by name or id across projects, a scenario by name or id. A table, the groups' queue included, is built by a plain function from the API's items, so it is tested with no server. `get sentences`, `get types` and `get vocabulary` (`cmd_get_vocabulary.go`) read the vocabulary in process, as `show vocabulary` does.
  - `add project`, `remove project|execution` and `stop execution` (`cmd_add.go`, `cmd_remove.go`, `cmd_stop.go`) act through the web API. A removal or a stop first reads what it acts on, refuses what the server would (a running execution, an execution that ended), says what will happen and asks for the name to be typed (`confirm.go`); `-y` skips the question, and an input that is not a terminal is refused before anything runs unless `-y` is given. `check` (`cmd_check.go`) asks the server with `-p`, or checks a folder in process with `-d`, as the validate use case does for both.
  - `run` takes one of three sources (`cmd_run.go`). With `-p` it asks a Sauron that answers at `--server` to validate and create the execution, through `client`, and follows it through the event stream; with none answering, it takes home's lock (`homelock.go`, which `serve` also takes) and runs the server's own use cases in process, on the `asRecorder()` graph, so the execution is kept in the home. With `-d` or `--git` it opens the project through `project/service`'s `OpenLocal` or `OpenGit` before the graph exists, so the project's types and values reach the configuration first, and runs the run use case, keeping nothing. Every source validates, resolves `-t` and `-l` against the check's scenarios (`cmd_run_select.go`), then follows the execution through a `runDriver` (`cmd_run_follow.go`); a run of `-p` creates it on a `runHost` (`cmd_run_host.go`), the server's client or the in-process use cases,, whose first signal stops the execution, and prints it by groups through `runPrinter` (`cmd_run_printer.go`).
  - `retry execution` (`cmd_retry.go`) is `run -p` on the same `runHost`, with the scope, values and name it copies from a finished execution as the web app's Retry does. `logs` (`cmd_logs.go`) reads a scenario's log through the web API and, with `-f`, follows the execution's event stream; `get -w` reprints a list on each event (`reader.repeat`, `cmd_read.go`).
  - `serve` serves the web app (`cmd_serve.go`): it builds the server's graph and waits in `serveWith` for the first signal, then stops the server once. The root (`cmd_root.go`) runs nothing: it prints its help, and its flag error names the commands that take an unknown flag. `cmd_serve_execution_runner.go` is the server's `service.Runner`: each execution is one `execute` on a graph of its own, which shares only the server's pool tree, its error output and the step groups, and masks with its own mask.
  - `mcp` (`cmd_mcp.go`) builds the server's graph without the store, so it keeps no execution and two agents' processes share no file of them. It refuses while a Sauron server answers `/api/v1/info` on the port, then serves `server/mcp` on stdin and stdout until stdin ends, and stops the executions. It stays idle, so a first signal cancels it; nothing but the protocol writes to stdout.
  - `export commands` and `export configuration` build no graph and load no configuration: they read the command tree and `config.Keys`.
- **The use cases** are the one contract the adapters (`cmd`, `console/server/rest`, `console/server/mcp`) call, `usecase.UseCase[R, O]`, held by `internal/app/usecase` with `Error`, `FieldError`, `Page` and `SettingEntry`. Each module's `usecase` package is flat, with files by subject, and its own `NewFxOption`: `internal/execution/usecase` the executions, the run, validation, the vocabulary, the plugins, the event stream and a project's parameters and types; `internal/project/usecase` the projects (add, browse, fetch, get, read a file, update, remove); `internal/console/usecase` the info, the configuration and the list of projects, which join the modules for the browser.
  - `Error` is a refusal a caller can act on: a kind the adapter maps to a status, a code and every problem at once. `document_encode.go` encodes every exported document, in JSON or YAML.
  - The execution use cases are thin adapters over `service.ExecutionService`. A create checks its own fields first and is scheduled only when it has none, so a refused request reserves nothing.
  - The subscribe use case filters a client's events before they are queued, so other executions' events never fill its buffer, and wraps each in the stream's envelope in a stage of its own (`event.Pipe`).
  - The read use cases project the fold under the execution's read lock, and each result names the last event it reflects (`EventID`); logs and traces are streamed from the scenario's folder in the report.
  - A configuration entry or a plugin setting is built only by `NewSettingEntry`, which drops a sensitive value; the configuration's other values pass through the mask, since a public value may hold a secret.
- **`internal/console/server`** is the HTTP server: it listens on loopback, binds the REST controllers under `/api/v1`, the MCP endpoint at `/mcp`, and hands every other path to the bundle. Every route runs the request log, `rest.WriteErrors` (the only writer of error bodies, masked), the recovery, then the security chain (`security.go`: headers and CSP, the Host check, cross-origin protection, the Origin check, `no-store` under the API, a JSON body for a state change), which `TestSecurity` pins. A request's context is cancelled before `Shutdown`, so an open event stream does not hold the stop.
  - **`server/rest`** is the `/api/v1` adapter: one `<name>_controller.go` per resource, attaching its routes in `Bind`, and JSON through `encoding/json/v2` and its own validator.
  - **`server/mcp`** is the MCP adapter: one `*mcp.Server` whose tools each call the use case a REST route calls (`wait_execution` alone has no route), with errors masked by the graph's mask. It serves stateless Streamable HTTP at `/mcp`, behind the same chain, and stdio for `sauron mcp`. `testdata/golden/tools.json` pins the tools.
  - **`server/ui`** embeds the bundle (`static/`, built by `make webapp/build`; a placeholder page without it) and answers `index.html` for a client route. Only a hashed file is cached as immutable.

### Service layer (`internal/execution/service`)

The service layer the use cases call; it is not `integration/service`, the contracts of the outside systems. `internal/execution/service` holds the contracts (`types.go`: `Runner`, `DiscoveryService`, `FeatureParser`, `PluginService`, `ExecutionService`, `ScenarioInitializer`, and what a project must give the execution module, `ProjectSource` and `ProjectResolver`) and `internal/execution/model` the data they pass: the plan, the events, their fold `RunState`, the states, the execution's snapshot. `RunState.Apply` takes one event and returns a `RunChange` naming what moved, so each reader rewrites only that. Four packages implement the contracts, each with its `NewFxOption`, and meet only through them; `internal/execution/fx.go` composes them.

- **`service/discovery`** resolves a path into its feature files (a `.feature` file, or the ones directly inside a project and in its folders one level down, hidden and linked folders skipped, each named by its `/` separated path in the project) and parses them. Given an `os.Root`, every read goes through it, so a symlink that leaves the project is never followed. A scenario's group is its `@sauron_group_<name>` tag; two groups on one scenario is a `group:` error, returned with the feature so the validate use case still checks its steps.
- **`service/runner`** is the `service.Runner`: it makes one `run` per `Run` (`run.go`), which owns that run's folder, slots, publishing, telemetry files and report, so two runs share only the process's pools.
  - It parses every file before anything runs, plans one suite for the scenarios in no group and one per group, and starts every suite at once on `suitePondPool`. A group's suite runs godog at concurrency 1, so its scenarios run in the order written; the rest run at the run's concurrency.
  - A scenario runs only while it holds a slot of the run's subpool of `scenarioPondPool`. The slot is taken in the scenario initializer, not in a Before hook, because godog runs every Before hook even after one failed; it is given back after the cleanup.
  - A drain ends the run's admission: the running scenarios finish and the waiting ones are cancelled without running; a cancel still interrupts their step.
  - The scenario's hooks are decorators around the integration's initializer (`decorateInitializer`, `godog_suite_runner.go`, first outermost): the finish event, the slot, the telemetry files' close, the span, their open, the start event, the step events, the timeout, the scenario's identity. The files open inside the span, so the trace id is known, and before the start event; they close outside the span, so its last export is written before they close. The timeout is lifted before the integration's cleanup runs.
  - Every event goes through one `publish`, `newMaskedPublish`, the run's one masking stage. Every subscriber is blocking, so none loses an event, and the run returns only once each has read the closed bus. A run refused before it started (discovery, parsing, the report folder) has published nothing and leaves the bus to whoever made it.
  - **`runner/report`** is one of the run's subscribers: it writes the [report directory](https://raitonbl.github.io/sauron/reference/report-directory/) from the events alone, rewriting atomically only the files a `RunChange` names, and the run's `overview.yaml` once it has caught up with the events. A write error never fails a scenario: it fails the run.
- **`service/scheduler`** is the `service.ExecutionService`, the one stateful component: every execution, in memory, with its snapshot and fold. `Schedule` checks and reserves the name and the report folder under one lock and returns every clash at once. Each execution is one task of the app pool, which makes the run's bus, attaches the execution's subscriber and the request's observers, and runs the plan on the graph's `service.Runner`; the final state is set only once every event is folded. The subscriber turns each change into an API event on level 2, a bus with a ring of 4096 whose drop subscriptions, of 4096 too, close a client that falls behind. `Remove` moves the folder out of the store before forgetting the execution, so a failed move leaves it listed for a retry; the moved folders are purged outside the scheduler's lock, by `Remove` before it returns and by each prune, and a failed purge is logged and retried by the next. Its stop hook runs before the app pool's, and stops the executions a shorter stop left running.
- **`service/store`** keeps the web app's executions under `<home>/executions/<project>/<id>/` (the record, the report and a Git project's worktree), so they outlive the server; only the scheduler uses it, in the server's graph (`execution.WithStore()`). At start an unfinished record is saved as interrupted, since a run never outlives the server that started it; the scheduler removes the finished executions beyond a project's retention (`store.Expired`). One server per home is assumed: nothing locks across processes.

### Projects (`internal/project`)

- **`service`** is the project service of `<home>/projects`: the local folders there and the Git clones Sauron added, each marked by `.git/sauron.json`. It lists, adds, fetches, reads one file of and removes a project, and browses a repository's folders before it is added. A removal goes through `service.ExecutionService`, which refuses it while an execution of the project runs and deletes its executions with it. It implements execution's `ProjectResolver`, so the server opens a project at the commit an execution pinned and saves its shared values (`SaveValues`): a local project's values file edited in place as YAML nodes, a Git project's in its marker, which `describe` lays over the clone's values file. `OpenLocal` and `OpenGit` are the command line's: a folder, or a checkout in a temporary folder, from the home's clone when that project is added; the run adds nothing to the home. In the server's graph a start hook deletes the executions of a project whose folder vanished.
- **`service/git`** runs the host's `git`, so its credential helpers and SSH configuration apply, with every positional argument after `--` and no prompt. A file lock per clone (`.git/sauron.lock`, on darwin and linux), shared by the command line and the server, is held around what changes the clone.
- **`usecase`** holds the project use cases, and **`model`** the project summary and the folder tree.

### Events (`pkg/event`)

An ordered, in-memory publish and subscribe bus, `event.Bus[E]`, for any event type; its users are a run's events (level 1) and the server's event stream (level 2).

- **Order:** `Publish` takes the bus's turn (a 1-slot channel, not a mutex, so a waiting publisher is durably blocked in a `synctest` bubble), stamps the event with a strictly increasing ULID and the time, hands it to every subscription and releases the turn: one total order per bus.
- **Subscriptions:** a drop subscription is closed when its buffer is full and resumes with `Subscribe(lastID)`; a blocking one makes the publisher wait, so it loses nothing. A filter runs inside `Publish`, before queuing, so a refused event takes no room. `Attach` runs a consumer on a blocking subscription as a task of the pool it is given.
- **The ring:** `WithReplay(n)` keeps the last n events. `Subscribe(from)` replays what follows an id still in the ring; any other id starts with one reset envelope.
- **The end:** `Close` refuses later publishes; `Wait` returns once every blocking subscription has been closed by its owner.
- **Forbidden:** a subscriber publishing on the bus it reads, and a filter that blocks, locks or publishes: both run while the publisher holds the bus.

### Contracts (`internal/execution/integration/service`)

The contracts of the outside systems, one file per role, shaped by behaviour, not by sentence. A method sets no timeout of its own: it receives the scenario's ctx as it is, and a waiting method checks until ctx is done. Every method receives typed values.

- **`Repository`** is the one Git host: the project and the branch in context, the merge request, staged changes (`VersionIsStaged` for every manifest ecosystem) and the Git events.
- **`Engine`** runs workflows and holds every expectation. **`GitEngine`** adds what only the repository's own CI can do; Argo Workflows is a plain `Engine`. **`MergeRequestStarter`** starts a workflow on a merge request: GitLab's CI has it, GitHub's does not.
- **The roles** are the parts of the scenario's State each provider sees (`RepositoryState`, `EngineState`, `CIState`, `FileState`, `ValueState`).
- **The toolkit's contracts** are split by what they work on: files (`Downloader`, `Checksums`, `Archives`, `Artifacts`, `Files`), registries (`Packages`, `Images`) and commands (`Commands`, `Containers`); `ArtifactSource` is how the tools reach an engine's artifacts.
- `status.go` is the status model and `tables.go` the table schemas the binder decodes with; providers never read a table. `mock/` holds one `MockBased<Interface>` per contract.

### Service building blocks (`internal/execution/integration/service/lifecycle`, `service/expect`)

The rules every built-in provider shares, so a provider implements only the calls to its service.

- **`lifecycle.Worktree`** implements every repository sentence but `Project` (the lazy branch, the merge request, staging and the manifest editors, the one commit) over a provider's `WorktreeHost`.
- **`lifecycle.RunTracker`** finds the run the expectations refer to, from a `RunRecorder` (an engine Git events never start) or a `RunFinder` (a Git engine), and holds the start rules.
- **`lifecycle.UndoStack`** holds what one scenario's provider must undo, pushed when it creates something and run last first at the cleanup.
- **`expect.Expectations`** implements every workflow and job expectation over a provider's `RunSource`, waiting with `watch`; a mismatch carries what it expected and what it found. A job's log is streamed to a capped file in the scenario's folder and checked without being loaded.
- **`service/workspace`** is a scenario's files by alias and source: a source is fetched once (`… again` fetches anew), written as `.part` and renamed when complete, capped and retried. It also holds the one HTTP retry loop and the URL redaction.

### Integration (`internal/execution/integration`)

The integration extends godog's vocabulary; parsing and running Gherkin stay in the service layer, which reaches it only through `service.ScenarioInitializer`.

- **The vocabulary** (`vocabulary*.go`) is one table, `coreSentences`: each sentence declares its expression, keyword, description, example, table columns, what it needs of the engine, and the method it binds to. `TestSentenceDeclarations` parses and binds every example through the real binder.
- **`catalog.go`** is the one catalog of sentences, Sauron's and the plugins', read by `run`, `check`, the vocabulary and the web app alike. It is filled once the application has started, after the plugins launched, and refuses a text two sources declare. A sentence the configured engine cannot carry out is still bound, and fails with its reason when it runs.
- **`initializer.go`** gives each scenario its State, its folder (removed after the cleanup, whatever the outcome), its commit message, a binder, one driver and one toolkit with every sentence bound to them, and the cleanups, on a ctx cut from the scenario's cancellation. It reports the scenario's engine activity as soon as a step changes it, so a run's URL shows while the step still waits on it.
- **`runtime`** is how a step runs, generic and injected with what is service-specific: the placeholder types (`ParameterTypes`, the custom types decorating their base type), `Declare`, the one way to compile an expression, the `Binder`, the one path to godog, which fills and converts every value before the method runs, the dynamic values (`text/template` restricted to the allowed fields) and the scenario's `State`, writable only while a step runs. It shadows the standard library's package name.
- **`builtin`** holds the built-in providers, run in process. The driver factory builds each scenario's driver from the repository kind and the engine kind, with no fallback between kinds; the toolkit factory builds the tools once, shared by every scenario but the archiver, one per scenario because it remembers the archives it checked.
  - **Git providers** (`gitlab`, `github`): a `Repository`, a `lifecycle.Worktree` over the provider's host, and a `CI`, which embeds it, so they share one undo stack. **`argo`** is an engine only, reaching the Argo Server's REST API through its own client, since the Go SDK would pull in Kubernetes.
  - **The tools** (`http`, `checksum`, `archive`, `maven`, `npm`, `image`, `process`, `container`) and the providers never import each other: `toolkit.go` joins them, the providers through `service.ArtifactSource`. `process` starts a program in its own process group, registered in the process's `procgroup.Registry` while it runs.
  - **`archive`** is one engine plus small format packages (`zip`, `tar`, `codecs`): the engine holds the limits, the safety rules and the table matching, and checks an archive once per scenario before anything is read or written from it. The decoders cap the window a stream declares (zstd at 128 MiB, xz at 64 MiB) before allocating it: the budget bounds the output, the cap the memory. lzip is not offered, because its reader panics on a short file and reads it whole before inflating.

### Plugins (`internal/execution/integration/plugin`)

Sauron's side of the extensions, which run over HashiCorp go-plugin; the plugin's side is the `plugin-sdk` module ([plugin-sdk/README.md](../plugin-sdk/README.md)).

- **The launcher** starts the binary with none of Sauron's environment, shakes hands and reads its capabilities: the sentences, the settings schema and the metadata, refused as the SDK's `Serve` would refuse them.
- **`grpcRegistry`** is the plugins' sentence source of the catalog. At start it launches every plugin on `pluginPondPool`, then, unless the graph has `plugin.WithoutSettings()`, resolves each plugin's settings from the configuration and its environment variables against the schema, adding every sensitive value to the mask, then, only with `plugin.WithConfigure()`, configures each. Every failure is reported, and every plugin that started is stopped when a stage fails. Its `List` is the `service.PluginService`, with no value for a sensitive setting.
- **A plugin's sentence** is declared against the run's placeholder types and bound to a call of `Execute` with the filled values, the State's snapshot and its files; the response's changes are applied before the step ends.
- **Traces:** when Sauron records traces, `Configure` hands the plugin a broker id on which the client serves OTLP, and the received spans are ended on Sauron's own processors. The plugin's half: [Protocol](https://raitonbl.github.io/sauron/reference/plugin-contract/#protocol).
- **Logs:** a plugin's stderr is logged through Sauron's logger, each hclog line as one entry under `plugin.<name>`, masked; a line that is not hclog JSON is kept whole as its message.

### Testing

- **The test plugin** (`internal/cmd/plugin_test.go`) is the plugin the graph tests share. It refuses the settings it is sent under `refuse`, so validate's graph fails if it ever configures, and run's tests check it is configured.
- **Clients without interfaces of our own** are tested on their transport: `builtinmock.MockBasedRoundTripper` answers each request with a responder, with no socket, so it works in `synctest` bubbles; `internal/app/telemetry` keeps a package-local copy, since `app` may not import `integration`.
- **GitLab's services** are testify mocks of client-go's service interfaces, set on a real client.
- **The goldens** of the exported documents and the REST samples are regenerated with `-update` (`go test ./internal/execution/usecase -run TestGetVocabularyUseCaseExecuteMatchesTheSample -update` for the vocabulary and the REST samples written from real output).

## CI

`.github/workflows/cli.yaml` (when it runs: the root [CI](../README.md#ci)) has no manual trigger, since its build needs the bundle `webapp.yaml` uploads to the same run. Every job runs in an Ubuntu container and is one Make target, so a failure reproduces with `make cli/<target>`:

- The check stage: `lint` runs `make cli/lint` and checks that `go.mod` and `go.sum` are tidy; `test`, in parallel, runs `make cli/cover` and prints the coverage. Neither needs the bundle.
- The build stage: `build`, once both pass and the web app's bundle is built, builds `darwin_arm64`, `darwin_amd64`, `linux_amd64` and `linux_arm64` with the downloaded bundle (`make -o webapp dist`), so the bundle is never rebuilt and an empty one fails. The commit stamped into each binary is the pushed commit.
- `scan` runs `make cli/scan` for the four binaries and keeps their SBOMs as `cli-sbom` either way.

The tests run on Linux only: the macOS binaries are built and scanned, never run, and not signed.
