# ADR-0031: An execution keeps only its outcome, derived once from its events, and each project keeps a bounded history in Sauron's home

Status: Proposed · Date: 2026-12-02 · Importance: normal

## Context

- An execution's outcome was computed twice, from the run's own result and from the events it told, and the two could disagree. Production read one boolean of that result.
- Finished executions were kept in memory until a user deleted them and were lost on restart. A cap waited for a memory figure that was never measured.
- Executions now live in Sauron's home, beside their report directory and their checkout (see ADR-0038), so they survive a restart and fill the disk unless something removes them. A count alone keeps a quiet project's old executions; an age alone lets a busy project pile up.
- A restart can stop an execution halfway, and its record would otherwise claim to be running forever.
- The web app lists executions per project, and a user tells them apart by name.
- The started plugins were reported in more than one place, each reader assembling the list its own way.
- A request for one page of a scenario's logs or traces read the whole file into memory.

## Decision

- **An outcome is derived once, from the run's events.** A run tells what happened only through its events and returns nothing but an error. The execution's final state is decided once from those events: cancelled; errored when it never started, failed to run, or never told its end; otherwise passed or failed.
- **Each execution keeps its outcome, never a run result.** The web app keeps a finished execution's state, its events' summary and its error in Sauron's home, under its project.
- **Each project keeps a bounded history.** Two limits apply per project: `web.execution_cache.number_of_records` (default 10) and `web.execution_cache.maximum_duration` (default 3 days). A finished execution goes when it is beyond the newest ones that number allows, or finished longer ago than that duration.
- **Pruning runs when an execution finishes, when the web app starts, and every hour.** Running executions never count toward the limits and are never removed.
- **Removal is whole.** Removing an execution, by pruning or by a user, deletes its record, its report directory and its checkout.
- **An interrupted execution ends errored.** When the web app starts, an execution not in a final state becomes ERRORED with the reason "interrupted: Sauron stopped". It is never resumed.
- **Execution names are unique per project** among the kept executions, running or finished. A pruned execution's name is free again.
- **`sauron run` records nothing in the web app's history.** Its report is written where the command says (see ADR-0011).
- **The started plugins are listed by one source,** with each plugin's alias, name, version and file, and every reader (the report, the plugins page) uses it.
- **Log and trace pages are streamed.** A page request reads the scenario's file once, keeps only that page's lines, counts the rest for the total, and stops when the request is abandoned.

## Alternatives considered

**Keeping the run's result beside its events:** two sources for one outcome, which could disagree.

**Counting running executions toward the limit:** starting an execution could prune another one, or be refused because the project is full.

**Keeping the report folder when a record is pruned:** the disk grows with folders nothing lists.

**Age checked only when an execution finishes:** a project nobody runs keeps its old executions forever.

**Resuming interrupted executions:** scenarios change real repositories and engines, so a partial rerun is unsafe.

**Marking interrupted executions cancelled:** cancelled reads as a user's stop, not a crash.

## Consequences

- One outcome per execution: the command's exit status and the web app's state come from the same derivation.
- A project holds at most the configured number of finished executions, none older than the configured duration once the next sweep runs, plus every running one.
- A restart keeps the history: kept executions are listed again, and none stays running.
- A pruned execution is gone with its report and its checkout; a report that must outlive the limits is copied out first.
- Memory for a page of logs or traces is bounded by the page, not the file.
- Published: [Running a collection](https://raitonbl.github.io/sauron/concepts/architecture/sauron-cli/running-a-collection/) (the run returns only an error; the final state decides the exit status), [Web app](https://raitonbl.github.io/sauron/concepts/web-app/) (executions kept per project, pruning, interrupted executions, unique names) and [Configuration](https://raitonbl.github.io/sauron/reference/configuration/#web) (the two limits).
- Related: ADR-0027, ADR-0011, ADR-0038.
