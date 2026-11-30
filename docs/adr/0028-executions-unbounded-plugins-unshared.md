# ADR-0028: Executions are unbounded until a measurement shows a cost, and plugin processes are never shared between executions

Status: Accepted · Date: 2026-11-29 · Importance: normal

## Decision

- The scheduler sets no bound on executions: each execution's task runs on the process's unbounded app pool, and only its scenarios and its plugin starts wait, for the process-wide limits of the pool tree ([ADR-0010](https://raitonbl.github.io/sauron/architecture/containers/sauron-cli/design-decisions/#adr-0010)). There is no queued state and no configuration key for it. Decided with the pool tree on 2026-11-29; confirmed the same day.
- A bound, on executions running their graph at once, is added only when a measurement shows a cost.
- A plugin process belongs to one execution's graph and is never shared across executions.

## Reason

- Each server execution builds a graph and starts every plugin process again, and executions are unbounded; whether that costs anything at the expected sizes (hundreds of scenarios per run, two to five executions, a handful of plugins) was not measured, and a change justified by performance needs its measurement (ADR-0035).
- A plugin is configured once per process, with one execution's settings and secrets, so sharing its process would break the isolation between executions with different parameters.

## Consequences

- An execution waits only for the pool tree's limits, and a plugin process lives and ends with one execution's graph; the graph tests and review check both.
- Published: [ADR-0010](https://raitonbl.github.io/sauron/architecture/containers/sauron-cli/design-decisions/#adr-0010), the pool tree and its process-wide limits.
- Related: ADR-0035 (a bound needs a measurement).
