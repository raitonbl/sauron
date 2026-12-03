+++
title = "Web app"
description = "The web app sauron serves with no command: where it listens, who may reach it, what it needs, how it stops, the pages it shows, and the contract of its API."
weight = 70

[extra]
kind = "concept"
audience = ["operator"]
+++


`sauron` with no command loads the configuration, starts the web app and prints its address on the output:

```text
http://127.0.0.1:7878/
```

Once the server listens, it opens that address in the default browser, unless `--no-browser` is given. When the browser cannot be opened, the web app logs it and keeps running; the address is always printed.

## How it is reached {#how-it-is-reached}

- **Where it listens.** On the loopback interface only, on port 7878 unless [`--port`](@/reference/commands.md#sauron) or [`web.port`](@/reference/configuration.md#web) names another, from 1 to 65535; the flag wins over the key. When another program uses the port, the web app fails to start and never tries another.
- **Who may reach it.** Only the computer it runs on, and any account or program on it. The server answers only to the names `127.0.0.1` and `localhost` with its port, refuses a request that comes from another site's page, and refuses with 415 a request that changes state with a body that is not `application/json`. The pages load nothing from another host.
- **Who else it serves.** The same listener serves Sauron's tools to [AI agents](@/concepts/ai-agents.md) at `/mcp`, under the same rules.
- **What it needs.** As `run`: the repository's token and an engine. An execution's parameters come from its own request, never the environment. It stops on a signal, as [Signals](@/reference/commands.md#signals) says.

## Projects {#projects}

The web app runs the [projects](@/concepts/projects.md) it keeps in Sauron's home. Its configuration page shows the home, read-only.

- **A project's feature files** are the `.feature` files directly in its folder, counted unread; subfolders are not read. The list is sorted by name.
- **A file's text** is read one file at a time, by its name: a feature file, the index or the values file, secret values masked. Any other path is refused, as is a file over 1 MiB. A request names a project and a file, never a path.
- **Shared values are set on the project's Parameters tab.** Each parameter its scenarios use has one; empty is none. A value is checked as [Parameters](@/reference/configuration.md#parameters) says, and a save that refuses one names it and saves nothing. A local project's values file is edited in place, keeping its comments and order, or created as `values.yaml`. A Git project's are kept with Sauron's mark of the clone and win over the repository's values file, which a fetch never touches. An execution that runs keeps the values it started with.
- **Nothing can lead out of a project.** A name that holds `/` or `\`, or is `.` or `..`, is refused, and so is a name that matches nothing. A symbolic link that leads outside the project cannot be read, at any depth: validation reports that file, and an execution fails before any scenario runs.

## Executions kept {#executions-kept}

- **The report directory** is the report: the web app generates nothing from it. It lives in the execution's folder in the home, so it survives a restart, and is written while the execution runs.
- **Each project keeps a bounded history,** set by [`web.execution_cache.number_of_records`](@/reference/configuration.md#web) (10 unless set) and `web.execution_cache.maximum_duration` (3 days unless set). Only that number of the newest finished executions is kept, and one that finished longer ago than that duration is removed. It is checked when an execution finishes, when the web app starts and every hour. A running execution never counts and is never removed.
- **Removing an execution is whole,** by that rule, by you or with its project: its record, its report directory and its checkout go.
- **A restart interrupts** an execution that had not ended: it becomes ERRORED and is never resumed.
- **An execution's name is unique within its project** among the kept executions, running or finished; the name of a removed one is free again.
- **An execution records its parameter values** and, for a Git project, its commit, and runs in a worktree of its own at that commit, so a later fetch never changes its files. It keeps no copy of the files: a past execution of a local project shows the folder's current files.

## The pages {#the-pages}

- **Home** lists the projects as cards, each with its latest execution, and **Running now**: the executions that run, in every project. Each card has a **Run** button, and a card or the **Add project** page adds a Git project.
- **A project** shows its description, tags, feature files, parameters with their shared values and custom types, and executions, with **Run**, its settings (the ref of a Git project), a **Fetch** for a Git project and **Remove**.
- **Executions** lists the executions live, with the choice to stop one or delete one; a tag lists only the executions that carry it.
- **New execution** starts an execution in the [three steps](#starting-an-execution) below, and asks before you leave it with unused choices.
- **An execution**, **a feature** and **a scenario** show their steps and outcome live, and an execution can be cancelled. Its **Report** button appears once it ends and shows the report directory's path.
- **Logs** and **traces** show a scenario's log lines and its trace, and refresh while it runs.
- **The vocabulary** lists the sentences, the placeholder types and the dynamic values; a project's own types are not listed.
- **The configuration** shows the configuration the app runs on, with a sensitive value drawn `****`, and the home. **The plugins** shows each declared plugin.

## Starting an execution {#starting-an-execution}

Opening **New execution** on a Git project fetches its ref. Validation, the scenarios offered and the run all use that commit, which the page shows and the execution records; **Fetch again** refreshes it and validates again.

1. **Scope.** The project is the one whose page you came from. You name the execution, unique among the project's kept executions; the name follows the project's until you edit it, with ` 2`, ` 3` added when a kept execution has it. Optionally, up to five tags, each 1 to 32 lowercase letters, digits and `-`, none twice, and a description of at most 280 characters. The project's scenarios follow, one row each, grouped by feature file: everything is selected by default. Each feature file shows how many of its scenarios are selected, or its number of problems when it does not validate; a scenario shows its tags, its feature's included, and its own problems. A search over scenario names and file paths, and the tags, which show a scenario carrying any tag pressed, narrow the rows; **Select shown** selects the rows shown, **Clear** selects nothing. A scenario opens in place to be read. Problems in the [index and values files](@/reference/configuration.md#project-files), or in a selected feature file, keep **Next** disabled; a problem in an unselected file is only a notice. Picking a problem opens the scenario that holds it at its line, or its whole file when no scenario does.
2. **Parameters.** The server finds the parameters the selected scenarios read as [dynamic values](@/reference/language.md#dynamic-values), each an input of its type, prefilled with its [shared value](#projects), else with its default. A value is checked as [Parameters](@/reference/configuration.md#parameters) says, and the server refuses the request naming the parameter. A change made here is for this execution and never saved. The step also sets the maximum concurrency.
3. **Confirm** sums up the choices, and **Start** validates the project and starts the execution.

## The API {#the-api}

The pages read and change everything through the web app's API, under `/api/v1`. Its contract is the OpenAPI 3.1 document [openapi.yaml](../../api/web/v1/openapi.yaml): every endpoint, its bodies, its error codes and the event stream.

## What's next

- [The web app's container](@/concepts/architecture/containers.md#web-app)
- [Configuration](@/concepts/configuration.md#what-a-command-needs), for what the web app and each command need
- [Signals](@/reference/commands.md#signals)
- [AI agents](@/concepts/ai-agents.md), for the tools an AI agent calls
