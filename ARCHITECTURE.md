# Architecture

_Last reviewed: 2026-11-29 · Owner: the maintainer_

How the parts of the repository fit together. How one module works inside is in its README's Architecture section, the rules are in [CONSTITUTION.md](CONSTITUTION.md), and why each choice was made is in [DECISIONS.md](DECISIONS.md). The product's own architecture, for users and plugin authors, is on the documentation site: [Context](https://raitonbl.github.io/sauron/concepts/architecture/system-context/) and [Containers](https://raitonbl.github.io/sauron/concepts/architecture/containers/).

## Shape at a glance

```
                       replace => ../plugin-sdk
  cli  ────────────────────────────────────────────►  plugin-sdk
  (sauron binary)                                     (Go library)
     ▲  │                                                  ▲
     │  │ starts, then calls over gRPC                     │ imports
     │  │ (the protocol: handshake, codec, traces)         │
     │  └────────────────────────────────────────────►  a plugin binary
     │
     │ runs the built binary (black box)
  integration-test

  webapp ──builds into──► cli/internal/console/web/app/static ──go:embed──► cli

  docs ──runs the built cli (sauron export vocabulary, commands, configuration)──► cli
```

- `cli` builds against the sibling `plugin-sdk` through the `replace` in `cli/go.mod`.
- A plugin is a separate binary built with `plugin-sdk`; Sauron starts it and talks to it over the protocol `plugin-sdk/protocol` defines.
- `cli` embeds the web app's bundle. In CI, `ci.yaml` runs `webapp.yaml` before `cli.yaml`; it lints, tests, builds and scans the web app and uploads the bundle as `webapp-bundle`, and `cli.yaml`'s build downloads it into `cli/internal/console/web/app/static` and never rebuilds it. Locally `make webapp/build` writes it, and `make cli/build` runs that first. Without a bundle `sauron` serves a placeholder page.
- `integration-test` imports neither: it runs the `sauron` binary `make cli/build` produces.

## Modules and dependency direction

`cli` depends on `plugin-sdk`, never the reverse; a plugin depends on `plugin-sdk` only and reaches `cli` over the protocol, at run time. The SDK ships the shared wire and the plugin's server; Sauron's client to a plugin and its factory live in `cli`. `integration-test` depends on no other module: it runs the binary. `webapp` is not a Go module: it talks to `cli` only through the HTTP API the binary serves, and reaches it at build time as the embedded bundle. `docs` builds the site with the CLI built from the tree: every Zola target first compiles `sauron`, then writes the vocabulary documents with `sauron export vocabulary` and the commands and configuration documents with `sauron export commands` and `sauron export configuration`. What may import what is a rule: [CONSTITUTION.md, pillar V](CONSTITUTION.md#v-architecture-and-dependency-management).

## Inside the CLI

Four layers, each calling only the one below or a contract of it:

```
cmd ──► usecase ──► service (contracts) ◄── service/discovery, service/runner, service/scheduler
          ▲  │                 ▲
   web/rest  └──► integration ─┘ (implements service.ScenarioInitializer; reaches engines, built-ins, plugins)
```

Under `internal/execution/`, except `web/rest`, which is `internal/console/web/rest`.

- `internal/cmd` is the only composition root: `cmd/fx.go` builds every command's graph with one function, `newFxOption`, from every package's one `NewFxOption`, which takes options only where its graph has variants, passing the options a variant needs; a package never adds another package's option. fx builds only what a command asks for, so that graph holds what any command may need, and its own options carry only what cannot coexist or must be built: the plugins' mode, the process's step groups and the server's pieces. Outside its `fx.go` a package only declares what it takes, and each lifecycle hook is appended by a provider in `fx.go` ([ADR-0032](DECISIONS.md)).
- `internal/app/usecase` holds the one contract the adapters call, `UseCase[R, O]`, and `internal/execution/usecase`, `internal/project/usecase` and `internal/console/usecase` the use cases; `cmd` and `internal/console/web/rest` are its two adapters.
- `internal/execution/model` holds the data types the services and use cases share: the events, their fold, the plan's features and scenarios, the project, the execution's snapshot; `internal/project/model` holds the project summary and the folder tree. A model never imports a service or a use case.
- `internal/execution/service` holds the contracts. Three children implement them and meet only through those contracts: `discovery` (feature files), `runner` (one plan) and `scheduler` (many executions). The scheduler runs each execution through `service.Runner`, so the two stay apart ([ADR-0027](DECISIONS.md)).
- `internal/execution/integration` extends godog's vocabulary: it holds the sentences and their expressions, the binding of a step to its call, the built-in sentences with the engine and repository clients and the tools behind them, and the plugin loading that adds sentences. Parsing and running Gherkin stay in the service layer, and the runner reaches the integration only through `service.ScenarioInitializer`.
- `pkg/event` is the bus both levels of events below travel on; `internal/app` is the base graph every command shares (configuration, mask, telemetry, the HTTP client, the pool tree).

The packages, files and types: [cli/README.md, Architecture](cli/README.md#architecture).

## Data and control flows

- **A run is a stream of events.** The runner publishes each run's events on one bus of its own (level 1), whose subscribers all block the publisher rather than lose an event, so each sees the whole run in one order. The scheduler's subscriber folds them into the execution's state and turns each change into an API event on the server's one bus (level 2), whose subscribers are dropped when they fall behind and resume from an event id kept in a ring.
- **Each reader folds its own state.** The terminal printer of `sauron run`, the report writer and the scheduler each apply the events to their own `model.RunState`; none shares it or publishes on the bus it reads.
- **One masking stage.** A run's events are masked once, before they reach its bus; every other output is masked by its graph's one mask ([ADR-0014](DECISIONS.md)). A plugin never receives Sauron's secrets ([ADR-0015](DECISIONS.md)).
- **`sauron run`:** the run use case schedules one execution on the command's scheduler and waits for it; the scheduler runs the plan on the graph's runner, and the run's final state decides the exit status.
- **The web server:** a create request goes through `rest` to the create use case, which checks it and schedules it; the scheduler runs it on a task of its own, through a runner that builds the execution its own graph; its events reach level 2, and the subscribe use case streams them to the browser as server-sent events.

The site's sequences: [Running a collection](https://raitonbl.github.io/sauron/concepts/architecture/sauron-cli/running-a-collection/).

## Lifecycle

- **One graph per command, and one per execution.** `cmd`, which creates the application, builds a command's graph on `app`'s base graph, the one `cmd`'s tests build too, starts it, calls the use case and stops it, even on failure. In the server, each execution runs in a graph of its own, which launches its own plugins and shares only the server's pool tree, its error output and the process's step groups ([ADR-0028](DECISIONS.md)).
- **The pool tree,** one per process, built by the command's graph and shared by every execution's:

  ```
  appPondPool       unbounded, no panic recovery, the only pool with a stop hook; what only waits runs here
  ├── scenarioPondPool  one worker per CPU: the ceiling of every run's scenarios
  │   └── slots           one subpool per run, sized by its concurrency
  ├── pluginPondPool    one worker per CPU: plugin starts
  └── suitePondPool     unbounded: each run's suites
  ```

  Where a task may wait is a rule: [cli/CONSTITUTION.md, pillar III](cli/CONSTITUTION.md#iii-resource-utilization).
- **Drain, cancel, kill.** Signals drain or cancel what runs, and the last one ends the process; a forced exit first kills the steps' process groups. Which signal does what: [Signals](https://raitonbl.github.io/sauron/reference/commands/#signals) and [Drain and cancel](https://raitonbl.github.io/sauron/concepts/architecture/sauron-cli/drain-and-cancel/).
- **Stopping a graph.** The scheduler's stop hook stops the executions a shorter stop left running; in the server's graph the scheduler is built first, so the plugin processes are closed before that wait, which may outlast the deadline. The HTTP client's idle connections are closed, and the app pool (`appPondPool`), built first, stops last and waits for every task. Every graph's stop is bounded by 15 seconds ([ADR-0030](DECISIONS.md)).
- **Exit statuses** 0, 1, 2 and 130, decided by one function ([ADR-0033](DECISIONS.md)): [Exit status](https://raitonbl.github.io/sauron/reference/commands/#exit-status).

## Component map

| Area | What it owns | Detail |
| --- | --- | --- |
| `cli/cmd`, `internal/app` | The entry point, the signals, the base graph, the mask, telemetry, the pool tree | [cli/README.md#entry-point-and-wiring](cli/README.md#entry-point-and-wiring) |
| `internal/cmd`, `internal/app/usecase`, `internal/execution/usecase`, `internal/project/usecase`, `internal/console/usecase`, `internal/console/web` | The commands and their graphs, the use cases, the HTTP server and its API | [cli/README.md#commands-and-use-cases](cli/README.md#commands-and-use-cases) |
| `internal/execution/model`, `internal/project/model` | The data types the services and use cases share: the events and their fold, the project, the execution snapshot |
| `internal/execution/service` | The contracts; discovery, the runner, the scheduler, the report | [cli/README.md#service-layer-internalexecutionservice](cli/README.md#service-layer-internalexecutionservice) |
| `pkg/event` | The ordered in-memory bus | [cli/README.md#events-pkgevent](cli/README.md#events-pkgevent) |
| `internal/execution/integration/service` | The contracts of the outside systems and their building blocks | [cli/README.md#contracts-internalexecutionintegrationservice](cli/README.md#contracts-internalexecutionintegrationservice) |
| `internal/execution/integration` | The catalog of sentences, the built-ins, the engines' providers | [cli/README.md#integration-internalexecutionintegration](cli/README.md#integration-internalexecutionintegration) |
| `internal/execution/integration/plugin` | Launching, configuring and calling the plugins | [cli/README.md#plugins-internalexecutionintegrationplugin](cli/README.md#plugins-internalexecutionintegrationplugin) |
| `plugin-sdk` | The SDK's packages and the protocol's contracts | [plugin-sdk/README.md#packages](plugin-sdk/README.md#packages) |
| `webapp` | The pages `sauron` serves and the bundle | [webapp/README.md#architecture](webapp/README.md#architecture) |
| `integration-test` | Black-box tests of the binary | [integration-test/README.md#what-it-checks-and-how](integration-test/README.md#what-it-checks-and-how) |
| `docs` | The documentation site, the product's specification | [docs/README.md#layout](docs/README.md#layout) |

## Why it is built this way

The CLI is layered, and its service layer binds scenarios through one contract ([ADR-0008](DECISIONS.md)). Plugins are separate processes over gRPC, isolated from Sauron's secrets ([ADR-0004](DECISIONS.md), [ADR-0015](DECISIONS.md)). `cmd` alone composes the graphs, so the graph a command ships is the one its tests build ([ADR-0032](DECISIONS.md)). The scheduler and the runner keep different lifetimes and graphs, so they stay apart behind `Runner.Run` ([ADR-0027](DECISIONS.md)). The web app is built and scanned before the CLI embeds it, so the binary ships only a scanned bundle ([ADR-0036](DECISIONS.md)).
