# ADR-0027: The scheduler runs many executions, the runner one plan, and they stay apart behind `Runner.Run`

Status: Accepted · Date: 2026-11-28 · Importance: CRITICAL

## Decision

- `service.ExecutionService` is the service of many executions (schedule, cancel, drain, remove, get, list, stop, events), implemented by `internal/service/scheduler`. `service.Runner` runs one `RunPlan`, implemented by `internal/service/runner`. `sauron run` goes through the scheduler too. Decided on 2026-11-28; confirmed 2026-11-29: the two stay separate packages that never import each other.
- The seam between them is `Runner.Run(ctx, service.RunPlan) error`. The run's parameters and maximum concurrency travel on the plan; the runner factory type and `cmd`'s `graphRunner` are gone. `Run` returns only an error and tells what ran on the plan's `Events`.
- `cmd` supplies the scheduler's `service.Runner`: `executionRunner` (`internal/cmd/cmd_root_execution_runner.go`) builds each execution's graph and runs the plan in it.
- The `Runner` interface stays general: a second kind of runner is likely.

## Reason

- Different graphs and different lifetimes. The scheduler is the CLI's one stateful component and keeps every execution; the runner keeps nothing between runs. In the server each execution has its own configuration, plugins and tracing, so its runner lives in a graph of its own, and the server's graph holds no runner and no scenario initializer.
- A merged package would need two Fx entry points, because the server's graph must get the scheduler without the runner, and it would give the server graph's package the godog and OpenTelemetry imports. Nothing is left to extract into a shared package: what the two share is already in `service` and `pkg/event`.
- The old factory seam carried a configuration that the scheduler patched and one of its two implementations discarded, and its name said factory.
- A second `Runner` (a dry run, a remote run) is expected, which keeps the interface general.

## Consequences

- Rule: [cli/CONSTITUTION.md](../../cli/CONSTITUTION.md), pillar V (depguard `servicerunner`, `servicescheduler`, `serviceimplementations`).
- Fact: [cli/README.md, Service layer](../../cli/README.md#service-layer-internalservice); [ARCHITECTURE.md](../../ARCHITECTURE.md), "Inside the CLI".
- Site: [Running a collection](https://raitonbl.github.io/sauron/architecture/containers/sauron-cli/running-a-collection/) and the layering record [ADR-0008](https://raitonbl.github.io/sauron/architecture/containers/sauron-cli/design-decisions/#adr-0008).
- The run's result return went with [ADR-0031](0031-service-surface.md).
