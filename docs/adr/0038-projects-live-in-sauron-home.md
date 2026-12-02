# ADR-0038: Every project lives in Sauron's home, one folder per project

Status: Proposed · Date: 2026-12-02 · Importance: normal

## Context

- The web app ran only the projects of one work directory, set by its own configuration key, while Sauron's home was set by another key. Two folder settings served one purpose.
- A project had no file that described it: its name was its folder, and it had no description, no tags and no shared values. Its typed parameters sat in a file of their own.
- Git projects are coming, and they need a place on disk, as local ones do. Executions now keep their reports, so they need a place that outlives a restart.
- A project could not be removed from the web app, and nothing said what happens to the executions of a folder that disappears.
- The validation before an execution read every feature file, so a broken file the user did not select blocked the run.

## Decision

- **Every project lives in Sauron's home.** Every project, local or Git, is a folder directly inside the `projects` folder of Sauron's home.
- **The home is set only by `SAURON_HOME`.** Unset, it is `~/.sauron`. The `home` and `web.workDirectory` configuration keys are removed, and the Configuration page shows the home read-only.
- **A project is described by its index file,** `index.yaml` or `index.json`. It holds the name, the description, the tags, the typed parameters and the custom types. The parameters keep the schema they had.
- **A values file is optional,** `values.yaml` or `values.json`. It holds non-secret shared values that prefill a new execution. An override made for one execution is never written back.
- **A local project is listed automatically.** Any folder in `projects` with an index file is one. Its key and its name are its folder name; its description and tags are read live from its index. Nothing registers it.
- **A project's feature files are the `.feature` files directly in its folder,** or in a Git project's sub-path. Subfolders are not read.
- **Executions live under the home,** one folder per execution in `executions/<project>/<execution-id>/`. It holds the execution's record, its report directory and, for a Git project, its worktree (see ADR-0040), kept until the execution is removed (see ADR-0031).
- **An execution keeps no copy of the project's files.** It records its parameter values and, for a Git project, its commit (see ADR-0040); a past execution of a local project shows the folder's current files.
- **Every read of a project goes through a root that no path can leave.** No path separator, `..` or symbolic link takes a read outside the project, at any depth and for the execution's whole life. A symbolic link that leads outside cannot be read, even one swapped in after the request was checked: a validation reports that file, and an execution fails before any scenario runs.
- **A project can be removed,** after the user types its name to confirm. Removal is refused while any execution of the project runs. It deletes the project's executions first, then its folder. For a local project, that deletes the user's files in the home, and the confirmation says so.
- **A vanished folder takes its history with it.** When the server starts, the executions of a project whose folder is gone, and that has no running execution, are deleted and logged.
- **The validation before an execution checks the index and the values always,** and a feature file only when it is selected. A problem in a deselected file is a notice, not a blocker.
- **One server per home is assumed.** Nothing guards against a second, apart from the lock on a Git clone (see ADR-0040).

[Projects](https://raitonbl.github.io/sauron/concepts/projects/) and [Configuration](https://raitonbl.github.io/sauron/reference/configuration/) state the outcome.

## Alternatives considered

**A work directory separate from home:** once projects live in the home, a second folder setting serves the same purpose and only adds a way to get them out of step.

**Registering local projects through Add Project:** it needs a picker and stored registrations for folders that Sauron can list by itself.

**Keeping history of a vanished folder:** it leaves orphaned data that nothing lists and nothing can remove.

**Validating the whole project before any execution:** a broken file the user did not select would block an unrelated run.

**Feature files at any depth:** it changes what a project is, and nested folders make paths and the selection of scenarios harder.

**A file copy of the project per execution:** it copies the whole project on every run, where a Git project's commit already pins its files.

## Consequences

- Sauron's state sits under one folder: projects in `projects`, executions and their reports in `executions`. Moving or backing up the home moves or backs up everything.
- Configurations that set `home` or `web.workDirectory` no longer load those keys; the home is moved with `SAURON_HOME`. The change is made in place, with no release.
- A project outside the home cannot run from the web app; it is moved into `projects` first, or run with `sauron run`.
- The web app reads only under the home, which reading through each project's root enforces at every depth, with the server's tests on separators, `..`, symbolic links that lead outside and symbolic links that stay inside.
- A typed parameters file of its own is no longer read; its content moves into the index unchanged.
- Removing a local project from the web app deletes the user's files. Only the typed-name confirmation and the running-execution check stand in the way.
- A past execution of a local project is not reproducible from Sauron alone: only its parameter values are kept.
- Two servers on one home may race on removal, startup clean-up and execution names; this is an accepted limit, not a guarded case.
- Published: [Projects](https://raitonbl.github.io/sauron/concepts/projects/), [Web app](https://raitonbl.github.io/sauron/concepts/web-app/#projects), [Configuration](https://raitonbl.github.io/sauron/reference/configuration/), [Report directory](https://raitonbl.github.io/sauron/reference/report-directory/).
- Related: ADR-0011, ADR-0019, ADR-0031.
