# ADR-0011: Every run writes a versioned report directory, and the web app keeps it as the execution's report

Status: Proposed · Date: 2026-12-02 · Importance: normal

## Context

- `sauron run` says how it goes on the error output, one plain line at a time, and prints the totals on the output at the end. Those lines are for people and may change.
- Scenarios in no group run in parallel, each with its own trace, and a signal can drain or cancel a run, or kill the process, before the run ends.
- The web app made each execution's report directory in the system's temporary folder. It lasted as long as the execution, and after a restart of the server it survived only as a folder nothing listed.
- The web app's live log and trace pages read the scenario files of the report directory while the run goes.
- The web app now keeps its executions under Sauron's home, beside their projects, and removes them by a retention rule.

## Decision

- **The report directory is what a program reads, and every run writes one:** to the `<report-dir>` given to `run`, or, without one, to a folder `run` makes and names. Its overviews declare an `apiVersion` and a `kind`. What a command prints is for people; scripts read the run's `overview.yaml`.
- **It is written live.** The files are rewritten as the run goes, so a run that stops leaves what it reached. The run's `status` is `running` until the run ends, then `finished`.
- **In the web app, the report directory is the report.** No other artifact is generated from it, on request or otherwise.
- **The web app keeps it with its execution,** in the execution's folder in Sauron's home (see ADR-0038), so it outlives a restart of the server.
- **The Report button shows it only once the execution ends.** Its dialog gives the project's URI and the report's path. There is no generating state.
- **It is deleted with its execution,** whether retention removes the execution (see ADR-0031) or the project is removed (see ADR-0038).
- **The command line is unchanged.** It writes the report at execution time, where it is told, and never into home.

[Report directory](https://raitonbl.github.io/sauron/reference/report-directory/), [Commands, `sauron run`](https://raitonbl.github.io/sauron/reference/commands/#sauron-run) and [Web app](https://raitonbl.github.io/sauron/concepts/web-app/) state the outcome.

## Alternatives considered

**Scripts parse the printed output:** the lines are written for people and may change, whereas versioned files (`apiVersion` and `kind`) can evolve without breaking scripts.

**A rendered HTML report generated on first request:** a second artifact, a renderer and a generating state for what the files already hold.

**Deferring only the overviews:** the live log and trace pages read the scenario files during the run, so only two files could wait, splitting one artifact in two.

## Consequences

- A script reads one file. The run's `overview.yaml` holds the status, the verdict and every scenario with its outcome.
- What `run` prints is for people and never has colour: one line per finished scenario on the error output, then the totals and `Report: <report-dir>`.
- Each scenario's evidence is in a folder of its own: its overview, its steps as written, its logs and its traces.
- Every run needs a folder it can write to. `run` refuses an empty `<report-dir>` and a folder that is not empty.
- The report can fail a run. A file that cannot be written makes the verdict `failed`, and changes no scenario's outcome.
- A web execution's report lasts exactly as long as its record (see ADR-0031).
- A report of a finished execution is ready the moment the button appears; nothing waits on a renderer.
- Published: [Report directory](https://raitonbl.github.io/sauron/reference/report-directory/), [Commands, `sauron run`](https://raitonbl.github.io/sauron/reference/commands/#sauron-run), [Web app](https://raitonbl.github.io/sauron/concepts/web-app/), [Configuration](https://raitonbl.github.io/sauron/reference/configuration/#web).
- Related: ADR-0031, ADR-0038.
