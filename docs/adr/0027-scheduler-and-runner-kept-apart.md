# ADR-0027: The scheduler runs many executions, the runner one plan, and they stay apart behind one run call

Status: Accepted · Date: 2026-11-28 · Importance: CRITICAL

## Decision

- The scheduler is the service of many executions (schedule, cancel, drain, remove, get, list, stop, events); the runner runs one plan. `sauron run` goes through the scheduler too. Decided on 2026-11-28; confirmed 2026-11-29: the two stay separate packages that never import each other.
- The seam between them is one call: the runner takes a context and a plan and returns only an error. The run's parameters and maximum concurrency travel on the plan; the runner factory and the composition root's own graph runner are gone. What ran is told only on the plan's event stream.
- The composition root supplies the scheduler's runner, which builds each execution's graph and runs the plan in it.
- The runner's contract stays general: a second kind of runner is likely.

## Reason

- Different graphs and different lifetimes. The scheduler is the CLI's one stateful component and keeps every execution; the runner keeps nothing between runs. In the server each execution has its own configuration, plugins and tracing, so its runner lives in a graph of its own, and the server's graph holds no runner and no scenario initializer.
- A merged package would need two Fx entry points, because the server's graph must get the scheduler without the runner, and it would give the server graph's package the godog and OpenTelemetry imports. Nothing is left to extract into a shared package: what the two share is already in the service layer's contracts and the event bus.
- The old factory seam carried a configuration that the scheduler patched and one of its two implementations discarded, and its name said factory.
- A second runner (a dry run, a remote run) is expected, which keeps the contract general.

## Consequences

- The scheduler and the runner never import each other, and only the composition root names their implementations; golangci-lint's import rules refuse anything else.
- Published: [Running a collection](https://raitonbl.github.io/sauron/architecture/containers/sauron-cli/running-a-collection/) and the layering record [ADR-0008](https://raitonbl.github.io/sauron/architecture/containers/sauron-cli/design-decisions/#adr-0008).
- Related: ADR-0031 (the run returns no result).
