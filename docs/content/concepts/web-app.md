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

- **A project's feature files** are the ones a run finds, directly in its folder and one folder down ([Units of test](@/concepts/units-of-test.md)), counted unread. The list shows each by its path in the project, such as `payments/refund.feature`, sorted by path; a feature's page shows the same path.
- **A file's text** is read one file at a time, by its path in the project: a feature file, directly in it or one folder down, or the index, the values file or a preset file, directly in it, secret values masked. Any other path is refused, `sub/index.yaml` and a file two folders down included, as is a file over 1 MiB.
- **Shared values are set on the project's Parameters tab.** Each parameter its scenarios use has one; empty is none. A value is checked as [Parameters](@/reference/configuration.md#parameters) says, and a save that refuses one names it and saves nothing. A local project's values file is edited in place, keeping its comments and order, or created as `values.yaml`. A Git project's are kept with Sauron's mark of the clone and win over the repository's values file, which a fetch never touches. An execution that runs keeps the values it started with. The Parameters tab edits no preset.
- **Presets are managed on the project's Presets tab.** It lists each [preset](@/concepts/units-of-test.md#presets) with its file, the parameters it sets, how many scenarios its tag names and the tag. **New preset** and **Edit** open a dialog with its name and one field per parameter of the index, empty when the preset leaves the parameter to the shared value; **Add a parameter** sets one the index does not declare, which is then a string. A name holds lowercase letters, digits and underscores, and one another preset file has is refused. A value is checked against its parameter's type, once [filled](@/reference/configuration.md#preset-files) when it holds a dynamic value, and a blank one is refused: leave the field empty instead. A value that holds one shows what it is filled to under its field. Saving writes `<name>.preset.yaml` (an existing `.json` file stays JSON, and a YAML file keeps its comments and order); a rename renames the file; **Remove** deletes it. A preset that scenarios use may be renamed or removed: the dialog says how many scenarios its tag names, and validation then reports their tags. A local project's files are written in its folder; a Git project's in Sauron's clone, never committed or pushed.
- **A fetch discards a Git project's preset files written in Sauron.** When the clone's preset files differ from the repository, opening the Files tab or **New execution**, both of which fetch, first asks: **Fetch and discard** fetches, **Cancel** goes to the Presets tab and fetches nothing.
- **Nothing can lead out of a project.** A path that holds `\`, more than one `/`, or a `.` or `..` segment is refused, and so is a path that matches nothing. A symbolic link that leads outside the project cannot be read, at any depth: validation reports that file, and an execution fails before any scenario runs.

## Executions kept {#executions-kept}

- **The report directory** is the report: the web app generates nothing from it. It lives in the execution's folder in the home, so it survives a restart, and is written while the execution runs.
- **Each project keeps a bounded history,** set by [`web.execution_cache.number_of_records`](@/reference/configuration.md#web) (10 unless set) and `web.execution_cache.maximum_duration` (3 days unless set). Only that number of the newest finished executions is kept, and one that finished longer ago than that duration is removed. It is checked when an execution finishes, when the web app starts and every hour. A running execution never counts and is never removed.
- **Removing an execution is whole,** by that rule, by you or with its project: its record, its report directory and its checkout go.
- **A restart interrupts** an execution that had not ended: it becomes ERRORED and is never resumed.
- **An execution's name is unique within its project** among the kept executions, running or finished; the name of a removed one is free again.
- **An execution records its parameter values** and, for a Git project, its commit, and runs in a worktree of its own at that commit, so a later fetch never changes its files. It keeps no copy of the files: a past execution of a local project shows the folder's current files.

## The pages {#the-pages}

- **Home** lists the projects as cards, each with its latest execution, and **Running now**: the executions that run, in every project. Each card has a **Run** button, and a card or the **Add project** page adds a Git project.
- **A project** shows its description, tags, feature files, parameters with their shared values and custom types, presets, and executions, with **Run**, its settings (the ref of a Git project), a **Fetch** for a Git project and **Remove**.
- **Executions** lists the executions live, with the choice to stop one or delete one; a tag lists only the executions that carry it.
- **New execution** starts an execution in the [three steps](#starting-an-execution) below, and asks before you leave it with unused choices.
- **An execution**, **a feature** and **a scenario** show their steps and outcome live, a scenario run with a preset marked `preset: <name>` with its tag, and an execution can be cancelled. A feature whose scenarios all start with one preset tag shows it as its **Feature preset**; its scenarios that run with it are not marked, and one whose own tag names another is marked `overrides <name>`. Its **Report** button appears once it ends and shows the report directory's path, and its **Retry** button opens [New execution filled from it](#retrying-an-execution).
- **Logs** and **traces** show a scenario's log lines and its trace, and refresh while it runs.
- **The vocabulary** lists the sentences, the placeholder types and the dynamic values; a project's own types are not listed.
- **The configuration** shows the configuration the app runs on, with a sensitive value drawn `****`, and the home. **The plugins** shows each declared plugin.

## Starting an execution {#starting-an-execution}

Opening **New execution** on a Git project fetches its ref. Validation, the scenarios offered and the run all use that commit, which the page shows and the execution records; **Fetch again** refreshes it and validates again.

1. **Scope.** The project is the one whose page you came from. You name the execution, unique among the project's kept executions; the name follows the project's until you edit it, with ` 2`, ` 3` added when a kept execution has it. Optionally, up to five tags, each 1 to 32 lowercase letters, digits and `-`, none twice, and a description of at most 280 characters. The project's scenarios follow, one row each, grouped by feature file: everything is selected by default. Each feature file shows how many of its scenarios are selected, or its number of problems when it does not validate; a scenario shows its tags, its feature's included, and its own problems. A search over scenario names and file paths, and the tags, which show a scenario carrying any tag pressed, narrow the rows; **Select shown** selects the rows shown, **Clear** selects nothing. A scenario opens in place to be read. Problems in the [index and values files](@/reference/configuration.md#project-files), or in a selected feature file, keep **Next** disabled; a problem in an unselected file is only a notice. Picking a problem opens the scenario that holds it at its line, or its whole file when no scenario does.
2. **Parameters.** The server finds the parameters the selected scenarios read as [dynamic values](@/reference/language.md#dynamic-values), each an input of its type, empty. Left empty, a parameter is not sent, so each scenario reads its preset's value, else the [shared value](#projects), else the default, in the order of [Parameters](@/reference/configuration.md#parameters); under the input, the step lists the value each preset of the selection sets and the project's, and says that an empty field leaves each scenario its value. A value typed overrides them all, for every scenario. Only a parameter no preset, shared value or default gives a value is required. A value is checked as [Parameters](@/reference/configuration.md#parameters) says, and the server refuses the request naming the parameter. A change made here is for this execution and never saved, to the project or to a preset. When the project has presets, the step first groups the selected scenarios by the preset they run with, with **No preset** for the others; a preset's name opens its values, read-only, each parameter of the selection it leaves unset marked **Not set by this preset**. The step also sets the maximum concurrency.
3. **Confirm** sums up the choices, and **Start** validates the project and starts the execution.

### Retrying an execution {#retrying-an-execution}

**Retry**, on a finished execution (`COMPLETE`, `FAILED`, `ERRORED` or `STOPPED`) and on its card in the project's executions, opens **New execution** filled from it ({{ <ref id="REQ-F-018.7" /> }}):

- **The name** is the finished execution's, with ` 2`, ` 3` added while a kept execution has it.
- **The scenarios** are the ones it selected, sent as it listed them unless the selection is changed. One that no longer exists at the commit fetched is dropped from the selection, and the Scope step says which.
- **The parameter values** are the ones it was given; they win over the presets, the shared values and the defaults. A value its scenarios with no preset read is taken as given only when every preset's scenarios that read the parameter read it too, so a value a preset gave is not resent and the preset still applies. A parameter the selected scenarios no longer read is left out.
- **The maximum concurrency and the description** are its own; its tags are not copied.

The new execution runs at the project's current commit, not the one the finished execution read. Every choice can still be changed before **Start**. A retry of an execution removed since shows the page-not-found page.

## The API {#the-api}

The pages read and change everything through the web app's API, under `/api/v1`. Its contract is the OpenAPI 3.1 document [openapi.yaml](../../api/web/v1/openapi.yaml): every endpoint, its bodies, its error codes and the event stream.

## What's next

- [The web app's container](@/concepts/architecture/containers.md#web-app)
- [Configuration](@/concepts/configuration.md#what-a-command-needs), for what the web app and each command need
- [Signals](@/reference/commands.md#signals)
- [AI agents](@/concepts/ai-agents.md), for the tools an AI agent calls
