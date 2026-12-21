# Architecture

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

  webapp ──builds into──► cli/internal/console/server/ui/static ──go:embed──► cli

  docs ──runs the built cli (sauron get vocabulary, export commands, configuration)──► cli
```

- `cli` builds against the sibling `plugin-sdk` through the `replace` in `cli/go.mod`.
- A plugin is a separate binary built with `plugin-sdk`; Sauron starts it and talks to it over the protocol `plugin-sdk/protocol` defines.
- `cli` embeds the web app's bundle: locally `make webapp/build` writes it and `make cli/build` runs that first; how CI hands it over is in the root [README](README.md#ci). Without a bundle `sauron` serves a placeholder page.
- `integration-test` imports neither: it runs the `sauron` binary `make cli/build` produces.

## Modules and dependency direction

`cli` depends on `plugin-sdk`, never the reverse; a plugin depends on `plugin-sdk` only and reaches `cli` over the protocol, at run time. The SDK ships the shared wire and the plugin's server; Sauron's client to a plugin and its factory live in `cli`. `integration-test` depends on no other module: it runs the binary. `webapp` is not a Go module: it talks to `cli` only through the HTTP API the binary serves, and reaches it at build time as the embedded bundle. `docs` builds the site with the CLI built from the tree: every Zola target first compiles `sauron`, then writes the vocabulary documents with `sauron get vocabulary` and the commands and configuration documents with `sauron export commands` and `sauron export configuration`. What may import what is a rule: [CONSTITUTION.md, pillar V](CONSTITUTION.md#v-architecture-and-dependency-management).

## Inside the CLI

The CLI is an application core, three modules and the commands that compose them. Under `cli/internal/`:

```
cmd ──────────► execution ◄──── project
 │  composes      ▲   ▲            ▲
 │                │   └─ console ──┘   (the web app: joins the modules for the browser)
 └──────────────► app                  (the core every graph shares)
```

- **`app`** is the core every command shares: the configuration (`app/config`), telemetry (`app/telemetry`), the one HTTP client, the secret mask, the pool tree and the base graph. It also holds the one use-case contract the adapters call (`app/usecase`). It imports no module.
- **`execution`** parses, validates and runs scenarios and keeps the executions. Its layers, from the top: `usecase` (what the adapters call), `service` (the contracts, implemented by `service/discovery`, `service/runner` with its `report`, `service/scheduler` and `service/store`), `integration` (the sentences, the built-in providers and tools, and the plugins) and `model` (the data its services and use cases share). The scheduler runs each execution through the `service.Runner` contract, so it and the runner stay apart ([ADR-0029](DECISIONS.md)); the store keeps the web app's executions in Sauron's home, and only the scheduler uses it.
- **`project`** holds the projects: the local folders and the Git clones of Sauron's home. Its layers are `usecase`, `service` (the project service and `service/git`, the host's `git`) and `model`. It depends on `execution`, never the reverse, and reaches it only through `execution/service`'s contracts: `execution` declares what it needs of a project, and `project` implements it.
- **`console`** is the web app: the HTTP server (`console/server`, with the REST adapter `server/rest`, the MCP adapter `server/mcp` and the embedded bundle `server/ui`) and the use cases that join the other modules for the browser (`console/usecase`). It reaches the modules only through their services and use cases.
- **`cmd`** is the only composition root: each module has one entry point, `NewFxOption`, which composes its own packages, and `cmd` composes the modules into a command's graph ([ADR-0017](DECISIONS.md)). `cmd`, `console/server/rest` and `console/server/mcp` are the three adapters of the use cases.

Inside each module a `model` imports no service or use case, a service calls no use case, and a module never reaches below another module's contracts; the rules and their linters are in [cli/CONSTITUTION.md, pillar V](cli/CONSTITUTION.md#v-architecture-and-dependency-management). The packages: [cli/README.md, Architecture](cli/README.md#architecture).

## Data and control flows

- **A run is a stream of events.** The runner publishes each run's events on one bus of its own (level 1), whose subscribers all block the publisher rather than lose an event, so each sees the whole run in one order. The scheduler's subscriber folds them into the execution's state and turns each change into an API event on the server's one bus (level 2), whose subscribers are dropped when they fall behind and resume from an event id kept in a ring.
- **Each reader folds its own state.** The report writer and the scheduler each apply the events to their own `model.RunState`; none shares it or publishes on the bus it reads. `sauron run` reads the execution as the web API serves it, from the server or from the same use cases in its process.
- **One masking stage.** A run's events are masked once, before they reach its bus; every other output is masked by its graph's one mask ([ADR-0024](DECISIONS.md)). A plugin never receives Sauron's secrets ([ADR-0008](DECISIONS.md)).
- **`sauron run -p`:** a project of the home. When a Sauron answers, `cmd` asks it, through the web API, to create the execution, and follows its event stream. When none answers, `cmd` takes the home's lock, which `serve` takes too, so one process writes to the home, and calls the server's create use case in its own process; the execution is kept in the home as the server keeps it. The final state decides the exit status.
- **`sauron run -d` and `--git`:** `cmd` opens the project through the project service (a folder, or a Git checkout in a temporary folder, from the home's clone when the project is added there), then the run use case schedules one execution on the command's scheduler and waits for it; the scheduler runs the plan on the graph's runner. These keep no execution and add no project to Sauron's home.
- **The web server** (`sauron serve`): a create request goes through `rest` to the create use case, which checks it and schedules it; the scheduler runs it on a task of its own, through a runner that builds the execution its own graph; its events reach level 2, and the subscribe use case streams them to the browser as server-sent events. The store writes each execution under Sauron's home, so the history outlives the server, and the scheduler prunes it to the configured retention.
- **AI agents:** an agent calls the same use cases as MCP tools, at `/mcp` of the running web server, behind the same security chain, or through `sauron mcp` on its standard input and output. `sauron mcp` builds the server's graph without the store, so its executions end with it, and it refuses while a Sauron server answers on the port. The wait tool blocks on the server's bus, bounded by a timeout.
- **Projects in the web app:** the project use cases add a Git project (a clone under Sauron's home), fetch it, read its files and remove it; a removal goes through the execution service, which refuses it while one of the project's executions runs and deletes its executions with it.

The site's sequences: [Running a project](https://raitonbl.github.io/sauron/concepts/architecture/sauron-cli/running-a-project/).

## Lifecycle

- **One graph per command, and one per execution.** `cmd`, which creates the application, builds a command's graph on `app`'s base graph, the one `cmd`'s tests build too, starts it, calls the use case and stops it, even on failure. In the server, each execution runs in a graph of its own, which launches its own plugins and shares only the server's pool tree, its error output and the process's step groups ([ADR-0022](DECISIONS.md)).
- **The pool tree,** one per process, built by the command's graph and shared by every execution's:

  ```
  appPondPool       unbounded; what only waits runs here
  ├── scenarioPondPool  one worker per CPU: the ceiling of every run's scenarios
  │   └── slots           one subpool per run, sized by its concurrency
  ├── pluginPondPool    one worker per CPU: plugin starts
  └── suitePondPool     unbounded: each run's suites
  ```

  The rules of the tree: [cli/CONSTITUTION.md, pillar III](cli/CONSTITUTION.md#iii-resource-utilization).
- **Cancel, kill.** A first signal cancels what runs, or stops `serve`, and the last one ends the process; a forced exit first kills the steps' process groups. Which signal does what: [Signals](https://raitonbl.github.io/sauron/reference/commands/#signals) and [Cancel and kill](https://raitonbl.github.io/sauron/concepts/architecture/sauron-cli/drain-and-cancel/).
- **Stopping a graph.** The scheduler's stop hook stops the executions a shorter stop left running; in the server's graph the scheduler is built first, so the plugin processes are closed before that wait, which may outlast the deadline. The HTTP client's idle connections are closed, and the app pool, built first, stops last and waits for every task. Every graph's stop is bounded by 15 seconds ([ADR-0023](DECISIONS.md)).
- **Exit status:** [Exit status](https://raitonbl.github.io/sauron/reference/commands/#exit-status).

## Component map

| Area | What it owns | Detail |
| --- | --- | --- |
| `cli/cmd`, `internal/app`, `internal/cmd` | The entry point, the signals, the base graph, the mask, telemetry, the pool tree; the commands and their graphs | [cli/README.md#entry-point-and-wiring](cli/README.md#entry-point-and-wiring) |
| `internal/app/usecase`, `internal/*/usecase`, `internal/console/server` | The use cases, the HTTP server, its API and its MCP tools | [cli/README.md#commands-and-use-cases](cli/README.md#commands-and-use-cases) |
| `internal/execution/model`, `internal/execution/service` | The shared data types, the events and their fold; the contracts, discovery, the runner, the report, the scheduler, the store | [cli/README.md#service-layer-internalexecutionservice](cli/README.md#service-layer-internalexecutionservice) |
| `internal/project` | The project service, the host's `git`, the project use cases | [cli/README.md#projects-internalproject](cli/README.md#projects-internalproject) |
| `pkg/event` | The ordered in-memory bus | [cli/README.md#events-pkgevent](cli/README.md#events-pkgevent) |
| `internal/execution/integration/service` | The contracts of the outside systems and their building blocks | [cli/README.md#contracts-internalexecutionintegrationservice](cli/README.md#contracts-internalexecutionintegrationservice) |
| `internal/execution/integration` | The catalog of sentences, the built-ins, the engines' providers | [cli/README.md#integration-internalexecutionintegration](cli/README.md#integration-internalexecutionintegration) |
| `internal/execution/integration/plugin` | Launching, configuring and calling the plugins | [cli/README.md#plugins-internalexecutionintegrationplugin](cli/README.md#plugins-internalexecutionintegrationplugin) |
| `plugin-sdk` | The SDK's packages and the protocol's contracts | [plugin-sdk/README.md#packages](plugin-sdk/README.md#packages) |
| `webapp` | The pages `sauron` serves and the bundle | [webapp/README.md#architecture](webapp/README.md#architecture) |
| `integration-test` | Black-box tests of the binary | [integration-test/README.md#what-it-checks-and-how](integration-test/README.md#what-it-checks-and-how) |
| `docs` | The documentation site, the product's specification | [docs/README.md#layout](docs/README.md#layout) |
