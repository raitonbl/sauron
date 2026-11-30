# ADR-0031: The service layer keeps no run result: the final state comes from the fold, and the contracts hold only what more than the runner uses

Status: Accepted · Date: 2026-11-28 · Importance: normal

## Decision

- **`service.PluginService`** (`List()`: alias, name, version and file of each started plugin) replaces the reported-plugins function type and the plan's plugins field; `internal/integration/plugin` implements it beside the descriptors, and the runner's report, the list-plugins use case and every other reader use it. Decided 2026-11-28; the rest of this record 2026-11-29.
- **No run result.** `Runner.Run` returns only an error; `ExecutionResult`, its `Passed()` and the runner's result collector are gone. An execution's final state is derived once, from the fold of its events: cancelled; errored (never started, a run error, or a run that did not tell its end); else the fold's passed or failed.
- **No retained result.** The scheduler keeps a finished execution's snapshot, fold and error, never the run's result. A cap on finished executions comes only with a memory figure.
- **`usecase.RunResult` is a type of its own** (the `<Op>Result` convention), holding the execution's final state; only the alias to the service type went.
- **Dead fields go:** `ScenarioResult.SetupFailed` and `CleanupFailed` and their tests; the rule they repeated is `ScenarioState`'s.
- **Runner-only names live in `runner`:** the not-implemented error and the step span's index attribute leave `service`, unexported as `errNotImplemented` (its text unchanged) and `stepIndexAttribute`. The plan's test-only fallbacks are gone: its `ID` and `Events` are required.
- **Log and trace pages are streamed:** a page request reads the scenario's file once, keeps only the page's lines (counting the rest for the total), and stops when the request's context ends.

## Reason

- Finished executions were kept until deleted, each with a full result of which production read one boolean, and passed or failed was derived twice, in ways that could differ.
- `SetupFailed` and `CleanupFailed` had no production caller and duplicated `ScenarioState`'s rule.
- The contracts package held names only the runner used, imported godog for them, and had plan fallbacks only tests used.
- A log page request read the whole file into memory.
- `usecase.RunResult` follows the use cases' `<Op>Request` / `<Op>Result` naming.
- The reported-plugins function type: not written down when it was decided.

## Consequences

- Rule: [cli/CONSTITUTION.md](../../cli/CONSTITUTION.md), pillars IV (naming) and V (the service layer); depguard `servicecontracts`, `servicerunner`.
- Fact: [cli/README.md, Service layer](../../cli/README.md#service-layer-internalservice) and [Commands and use cases](../../cli/README.md#commands-and-use-cases).
- Site: [Running a collection](https://raitonbl.github.io/sauron/architecture/containers/sauron-cli/running-a-collection/) (the runner returns only an error; the final state decides the exit code) and [Executing a step](https://raitonbl.github.io/sauron/architecture/containers/sauron-cli/executing-a-step/).
- The seam's signature is [ADR-0027](0027-scheduler-and-runner-kept-apart.md).
