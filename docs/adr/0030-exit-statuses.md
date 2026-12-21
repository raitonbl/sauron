# ADR-0030: Every command exits 0, 1, 2, 3, 64, 69 or 130, and a run's status is its execution's outcome

Status: Accepted · Date: 2026-12-21

## Decision

- **Six statuses that a script reads, documented on the commands page:**
  - 0: the command did its work, or the execution passed;
  - 1: the execution failed, a check found a file invalid, or the command was refused for what it names (no project or execution of that name, an execution that still runs);
  - 2: the execution errored, or Sauron could not do the command's work (a configuration that does not load, a home another process holds, a plugin that did not start);
  - 3: the execution was cancelled;
  - 64: the command was written wrong (an unknown command or resource, a flag the command does not take, a missing or malformed argument), refused before anything ran;
  - 69: the Sauron server the command needs could not be reached.
- **A run exits with its execution's outcome,** whether it ran in the command's own process or on the server it followed: passed 0, failed 1, errored 2, cancelled 3. A run that a signal cancels exits 3, even when every scenario that finished passed.
- **130 only for a process that a signal ends outside a run:** the server, `mcp`, and a command a second signal ends before the execution it follows has ended.
- **A command that only reads or changes the server's state exits 0 or one of 1, 2, 64 and 69;** it never exits 3.
- **One error line on the error output says what went wrong, and a second line, when there is one, the command that gets out of it.**

## Reason

- A pipeline must tell a failed scenario from an errored execution, a stopped one, a mistyped command and a missing server, without reading the output. 64 and 69 are the usage and unavailable statuses scripts already know, so they cannot be mistaken for an execution's outcome.
- Ctrl+C is the terminal's Stop and cancels the execution, so the cancelled outcome is the answer, as it is in the web app.

## Consequences

- Every outcome maps to one status; a unit test checks each status, and the integration tests check the statuses the binary exits with.
- A script written for the first release reads differently: 2 meant a refused command line and now means an errored execution, which 64 replaces, and an interrupted run exits 3 instead of 130.
- Published: [Exit status](https://raitonbl.github.io/sauron/reference/commands/#exit-status).
- Related: ADR-0023.
