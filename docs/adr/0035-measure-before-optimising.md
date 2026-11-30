# ADR-0035: Measure before optimising: a change justified by performance carries its measurement

Status: Accepted · Date: 2026-11-29 · Importance: normal

## Decision

- **A change justified by performance carries its measurement:** the benchmark or profile before and after, compared with benchstat. Benchmarks run without the race detector, ten times each.
- **Five benchmark families** sit beside the code they measure: the report writer (each event, and the overview), the OTLP JSON line, the run-start burst and the encoding of an execution change, the godog suite input, and the scenario log page. A benchstat baseline was recorded when they were written.
- **The sizes that matter:** hundreds of scenarios per run (about 500), two to five concurrent executions, a handful of plugins.
- **Nothing changes for a suspected cost until a measurement shows it.** The run-start burst of API events and the small items (a snapshot built for no reader, a span line encoded three times, feature files parsed several times) stay as they are.
- **`overview.yaml`** is read only by people during a run, and its writing was to change only if rewriting it cost at least 1 s per 500-scenario run. The report writer's benchmark showed it (500 scenarios: 14.5 s before, 7.5 s after). That benchmark hands the writer every event before the writer reads any, so the figure is for a writer that is behind the run. A writer that keeps up still rewrites the file on nearly every change, which costs what it did before. The report writer now rewrites the run's `overview.yaml` when it has caught up with the run's events and at the run's end; the final file is unchanged.

## Reason

- The CLI had no benchmark, no profiling hook, no startup measurement and no rule, so no performance claim could be checked.
- `overview.yaml` was rebuilt and replaced on every scenario start and finish, quadratic work on a blocking subscriber, while its cost at real sizes was a hypothesis. The suspected costs matter at 2000 scenarios and twenty executions and not at 30 and one, so the sizes had to be stated before measuring.
- Nothing but a person reads `overview.yaml` during a run, so the change needed no freshness stated for a program reading it.

## Consequences

- A performance claim is checked against these benchmarks with benchstat, and a suspected cost stays until a measurement shows it.
- Published: [Run a book](https://raitonbl.github.io/sauron/specification/features/#feat-02) and [Report and telemetry](https://raitonbl.github.io/sauron/use/report-and-telemetry/#report-directory) (the report is rewritten as the run goes).
