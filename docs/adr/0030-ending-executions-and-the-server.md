# ADR-0030: Executions and the server end through one stop, one owner of the signals and a bounded graph stop that leaves no step's program behind

Status: Accepted · Date: 2026-11-29 · Importance: normal

## Decision

- **Every graph's stop is bounded by 15 seconds** (decided 2026-11-29; confirmed the same day).
- **The scheduler's stop hook is the backstop.** At its graph's stop the scheduler stops every execution. It then waits for the runs that a cut-short stop cancelled, before the app pool waits. In the server's graph the scheduler is built before the catalog, so its wait is the last stop, but the pools and the server's plugin processes are closed before it: a run that outlasts the 15-second deadline cannot keep them alive. The explicit stop on the server's first signal stays.
- **The server stops once.** It waits for a stop request or the end of its context, then stops once. It returns `serve: <the context's error>` when the context has ended by then, else `shut down: <the stop's error>`, else nothing.
- **One owner of the signals.** The command publishes one state, what it is doing now, and the signal handler alone reads it to decide what a signal does.
- **The second signal outside a run ends the process** (it was the third), as it does while the command stops. During a run nothing changes: the first SIGINT drains, a SIGTERM or the second SIGINT cancels, the next signal ends the process. In the server the first signal cancels every execution and waits, the second ends the wait (`Error: serve: context canceled`), the third ends the process.
- **A forced exit leaves no step's program behind.** A step's program starts in its own process group; when a signal ends Sauron, or Sauron exits while a step is still stopping, every group is killed before the process ends. Plugin processes are not covered.
- **Idle connections close at the graph's stop:** the graph's HTTP client closes its transport's idle connections in a stop hook.

## Reason

- The scheduler registered no stop hook, so the command had to stop it on every path. The server stopped it in both branches, with two messages. When a stop request and an ended context were both ready, it returned success or an error at random.
- Whether the first signal drains or cancels was decided in two packages, with two flags, two goroutines and two contexts.
- A live run of the server showed that a third signal during its wait ended the process at once and could leave a running step's child process behind.
- The transport each graph built was never closed, so in the server its connections outlived the execution's graph.
- The second signal outside a run ending the process, and the 15-second deadline: not written down when it was decided.

## Consequences

- Each behaviour above has a test. The scheduler stops its executions at its graph's stop and waits for the cancelled ones. The server's graph closes the plugin processes before that wait. The server prints one message on its second signal. Signals escalate as stated. A forced exit kills the steps' process groups. The HTTP client closes its idle connections at the stop. A graph's stop is bounded.
- Published: [Signals](https://raitonbl.github.io/sauron/use/commands/#signals), [Drain and cancel](https://raitonbl.github.io/sauron/architecture/containers/sauron-cli/drain-and-cancel/) and [ADR-0016](https://raitonbl.github.io/sauron/architecture/containers/sauron-cli/design-decisions/#adr-0016).
