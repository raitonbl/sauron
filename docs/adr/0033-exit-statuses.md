# ADR-0033: Every command exits 0, 1, 2 or 130, decided by one function

Status: Accepted · Date: 2026-11-29 · Importance: normal

## Decision

- **Four statuses, documented on the commands page:** 0 success; 1 the command ran and failed (failed scenarios, an invalid feature file, any failure once it started); 2 the command line or the configuration was refused before the application ran (a flag, an argument, an unknown command, a configuration that does not load); 130 a signal ended it.
- **2 only before the application runs.** A failure after that is 1.
- **130 for any signal, winning over a clean result:** a run drained by a signal exits 130 even when every finished scenario passed, and `run`, `validate` and the server alike exit 130 when a signal ends them.
- **One function decides,** from the command's error, whether that error came before the application ran, and whether a signal arrived.

## Reason

- Every failure exited 1, so a pipeline could not tell failed scenarios from a bad configuration or an interrupt. The set had to be fixed before the first release, since it becomes a contract.
- Why a cancelled run exits 130 whatever its scenarios did, why 2 is kept for errors before the application runs, and why the server exits 130 too: not written down when it was decided.

## Consequences

- Every outcome maps to one status in one place; a unit test checks each status, and the integration tests check the statuses the binary exits with.
- Published: [Exit status](https://raitonbl.github.io/sauron/reference/commands/#exit-status).
