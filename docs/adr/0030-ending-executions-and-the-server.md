# ADR-0030: Executions and the server end through one stop, one owner of the signals and a bounded graph stop that leaves no step's program behind

Status: Accepted · Date: 2026-11-29 · Importance: normal

## Decision

- **Every graph's stop is bounded by 15 seconds** (decided 2026-11-29; confirmed the same day).
- **The scheduler's stop hook is the backstop.** At its graph's stop the scheduler stops every execution, and it waits for the runs that a cut-short `Stop` cancelled before the `appPondPool` pool waits. In the server's graph the scheduler is built before the catalog, so its wait is the last stop but the pools' and the server's plugin processes are closed before it: a run that outlasts the 15-second deadline cannot keep them alive (`TestServerGraphStopsThePluginsBeforeWaitingForTheRuns`). The explicit stop on the server's first signal stays.
- **`serveWith` stops once.** It waits for the stop channel or the context, calls `Stop` once, and returns `serve: <ctx error>` when the context has ended by then, else `shut down: <Stop error>`, else nil.
- **One owner of the signals.** `cmd` publishes one state (`cmd.State` and its `Activity`), and `escalate` alone reads it to decide what a signal does.
- **The second signal outside a run ends the process** (it was the third), as it does while the command stops. During a run nothing changes: the first SIGINT drains, a SIGTERM or the second SIGINT cancels, the next signal ends the process. In the server the first signal cancels every execution and waits, the second ends the wait (`Error: serve: context canceled`), the third ends the process.
- **A forced exit leaves no step's program behind.** A step's program starts in its own process group; when a signal ends Sauron, or Sauron exits while a step is still stopping, every group is killed before the process ends. Plugin processes are not covered.
- **Idle connections close at the graph's stop:** the graph's HTTP client closes its transport's idle connections in a stop hook.

## Reason

- The scheduler registered no stop hook, so the command had to call `Stop` on every path. `serveWith` called it in both branches, with two messages, and with both channels ready it returned nil or an error at random.
- Whether the first signal drains or cancels was decided in two packages, with two flags, two goroutines and two contexts.
- A live run of the server showed that a third signal during its wait ended the process at once and could leave a running step's child process behind.
- The transport each graph built was never closed, so in the server its connections outlived the execution's graph.
- The second signal outside a run ending the process, and the 15-second deadline: not written down when it was decided.

## Consequences

- Rule: [cli/CONSTITUTION.md](../../cli/CONSTITUTION.md), pillars III (the pool tree, the `go` statements that remain) and VII (lifecycle); verified by `TestNewFxOptionStopsTheExecutions`, `TestServerGraphStopWaitsForCancelledExecutions`, `TestServeTwoSignalsMessage`, `TestEscalatingSignals`, `TestForcedExitKillsStepGroups`, `TestNewHTTPClientClosesIdleConnectionsOnStop` and `TestInvokeBoundsTheStop`.
- Fact: [cli/README.md, Entry point and wiring](../../cli/README.md#entry-point-and-wiring); [ARCHITECTURE.md](../../ARCHITECTURE.md), "Lifecycle".
- Site: [Signals](https://raitonbl.github.io/sauron/use/commands/#signals), [Drain and cancel](https://raitonbl.github.io/sauron/architecture/containers/sauron-cli/drain-and-cancel/) and [ADR-0016](https://raitonbl.github.io/sauron/architecture/containers/sauron-cli/design-decisions/#adr-0016).
