# ADR-0031: The service layer keeps no run result: the final state comes from the fold, and the contracts hold only what more than the runner uses

Status: Accepted · Date: 2026-11-28 · Importance: normal

## Decision

- **One plugin service** lists each started plugin (alias, name, version and file). It replaces the reported-plugins function and the plan's plugins field. The plugin integration implements it beside the plugins' descriptors, and the run's report, the list-plugins use case and every other reader use it. Decided 2026-11-28; the rest of this record 2026-11-29.
- **No run result.** A run returns only an error; the execution result, its passed check and the runner's result collector are gone. An execution's final state is derived once, from the fold of its events: cancelled; errored (never started, a run error, or a run that did not tell its end); else the fold's passed or failed.
- **No retained result.** The scheduler keeps a finished execution's snapshot, fold and error, never the run's result. A cap on finished executions comes only with a memory figure.
- **The run use case has a result of its own,** named after its operation like every use case's result, holding the execution's final state; only its alias to the service's type went.
- **Dead fields go:** the scenario result's setup-failed and cleanup-failed flags and their tests; the rule they repeated is the scenario state's.
- **Runner-only names live in the runner:** the not-implemented error and the step span's index attribute leave the service layer's contracts and become unexported, the error's text unchanged. The plan's test-only fallbacks are gone: its identifier and its event stream are required.
- **Log and trace pages are streamed:** a page request reads the scenario's file once, keeps only the page's lines (counting the rest for the total), and stops when the request's context ends.

## Reason

- Finished executions were kept until deleted, each with a full result of which production read one boolean, and passed or failed was derived twice, in ways that could differ.
- The setup-failed and cleanup-failed flags had no production caller and duplicated the scenario state's rule.
- The contracts package held names only the runner used, imported godog for them, and had plan fallbacks only tests used.
- A log page request read the whole file into memory.
- The run use case's result follows the use cases' naming: a request and a result named after the operation.
- The reported-plugins function type: not written down when it was decided.

## Consequences

- The contracts hold only what more than the runner uses; golangci-lint's import rules keep the contracts from importing the runner, and the runner from importing the other service packages.
- Published: [Running a collection](https://raitonbl.github.io/sauron/architecture/containers/sauron-cli/running-a-collection/) (the runner returns only an error; the final state decides the exit code) and [Executing a step](https://raitonbl.github.io/sauron/architecture/containers/sauron-cli/executing-a-step/).
- Related: ADR-0027 (the seam's signature).
