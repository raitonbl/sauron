+++
title = "Web app"
description = "The web app sauron serve serves: where it listens, who may reach it, what it needs, how it stops, the pages it shows, and the contract of its API."
weight = 70

[extra]
kind = "concept"
audience = ["operator"]
+++


`sauron serve` loads the configuration, starts the web app and prints its address on the output:

```text
http://127.0.0.1:7878/
```

Once the server listens, it opens that address in the default browser, unless `--no-browser` is given. When the browser cannot be opened, the web app logs it and keeps running; the address is always printed.

## How it is reached {#how-it-is-reached}

- **Where it listens.** On the loopback interface only, on port 7878 unless [`--port`](@/reference/commands.md#sauron-serve) or [`web.port`](@/reference/configuration.md#web) names another, from 1 to 65535; the flag wins over the key. When another program uses the port, the web app fails to start and never tries another.
- **Who may reach it.** Only the computer it runs on, and any account or program on it. The server answers only to the names `127.0.0.1` and `localhost` with its port, refuses a request that comes from another site's page, and refuses with 415 a request that changes state with a body that is not `application/json`. The pages load nothing from another host.
- **Who else it serves.** The same listener serves Sauron's tools to [AI agents](@/concepts/ai-agents.md) at `/mcp`, under the same rules.
- **What it needs.** As `run`: the repository's token and an engine. An execution's parameters come from its own request, never the environment. It stops on a signal, as [Signals](@/reference/commands.md#signals) says.

## Projects {#projects}

The web app runs the [projects](@/concepts/projects.md) it keeps in Sauron's home. Its configuration page shows the home, read-only.

- **A project's feature files** are the ones a run finds, directly in its folder and one folder down ([Units of test](@/concepts/units-of-test.md)), counted unread. The list shows each by its path in the project, such as `payments/refund.feature`, sorted by path; a feature's page shows the same path.
- **A file's text** is read one file at a time, by its path in the project: a feature file, directly in it or one folder down, or the index, the values file or a preset file, directly in it, secret values masked. Any other path is refused, `sub/index.yaml` and a file two folders down included, as is a file over 1 MiB.
- **Shared values are set on the project's Parameters tab.** The tab is read-only until **Edit values**. Each parameter its scenarios use has one; empty is none. A value is checked as [Parameters](@/reference/configuration.md#parameters) says, and a save that refuses one names it and saves nothing. A local project's values file is edited in place, keeping its comments and order, or created as `values.yaml`. A Git project's are kept with Sauron's mark of the clone and win over the repository's values file, which a fetch never touches. An execution that runs keeps the values it started with. The Parameters tab edits no preset.
- **Presets are managed on the project's Presets tab.** It lists each [preset](@/concepts/units-of-test.md#presets) with its file, the parameters it sets, how many scenarios its tag names and the tag; past 8 presets the list is paged and gains a filter by name or parameter. **New preset** and **Edit** open a side panel with its name and one field per parameter of the index, empty when the preset leaves the parameter to the shared value; **Add a parameter** sets one the index does not declare, which is then a string. A name holds lowercase letters, digits, underscores and dashes, and does not start with a dash; one another preset has is refused. The name is checked while you type it, and a name that breaks the rule keeps **Save preset** locked. A value is checked against its parameter's type, once [filled](@/reference/configuration.md#preset-files) when it holds a dynamic value, and a blank one is refused: leave the field empty instead. A value that holds one shows what it is filled to under its field. Saving writes `<name>.preset.yaml` (an existing `.json` file stays JSON, and a YAML file keeps its comments and order); a rename renames the file; **Remove** deletes it, after a dialog. A save or a removal is confirmed at the top of the list. A preset that scenarios use may be renamed or removed: the panel says how many scenarios use the old tag, the remove dialog names the first five of them by file and line, and those scenarios then run on the shared values. A local project's files are written in its folder; a Git project's in Sauron's clone, never committed or pushed.
- **A fetch discards a Git project's preset files written in Sauron.** When the clone's preset files differ from the repository, opening the Files tab or **New execution**, both of which fetch, first asks: **Fetch and discard** fetches, **Cancel** goes to the Presets tab and fetches nothing.
- **Nothing can lead out of a project.** A path that holds `\`, more than one `/`, or a `.` or `..` segment is refused, and so is a path that matches nothing. A symbolic link that leads outside the project cannot be read, at any depth: validation reports that file, and an execution fails before any scenario runs.

## Executions kept {#executions-kept}

- **The report directory** is the report: the web app generates nothing from it. It lives in the execution's folder in the home, so it survives a restart, and is written while the execution runs.
- **Each project keeps a bounded history,** set by [`web.execution_cache.number_of_records`](@/reference/configuration.md#web) (10 unless set) and `web.execution_cache.maximum_duration` (3 days unless set). Only that number of the newest finished executions is kept, and one that finished longer ago than that duration is removed. It is checked when an execution finishes, when the web app starts and every hour. A running execution never counts and is never removed.
- **Removing an execution is whole,** by that rule, by you or with its project: its record, its report directory and its checkout go.
- **`sauron run -p` keeps its execution here too,** whether the web app runs it or, with no web app running, the command runs it in its own process: it shows in the project's history as one started from the page does ([`sauron run`](@/reference/commands.md#sauron-run)).
- **A restart interrupts** an execution that had not ended: it becomes ERRORED and is never resumed.
- **An execution's name is unique within its project** among the kept executions, running or finished; the name of a removed one is free again.
- **An execution records its parameter values** and, for a Git project, its commit, and runs in a worktree of its own at that commit, so a later fetch never changes its files. It keeps no copy of the files: a past execution of a local project shows the folder's current files.

## The pages {#the-pages}

- **Home** lists the projects in a table, each row with its tags, its source, its latest execution and how many executions it keeps, and **Running now**: the executions that run, in every project, each with **Open** and **Stop**. A filter by name or tag narrows the table, which shows 6 projects a page. With no project, the page says where to put one; when the filter matches none, it says so and offers to clear the filter.
- **Add project** adds a Git project: you give its URI and ref, fetch the repository, pick the folder that holds the project in a tree of the repository's folders, and name it in the card beside the tree, as [Adding a project](@/concepts/projects.md#adding-a-project) says. The **Add project** button stays locked, with the reason beside it, until the repository is fetched, a folder is picked and the project has a name.
- **A project** shows its description, tags and source, with **Run**, and five tabs: **Executions**, **Files**, **Parameters** (the shared values and the custom types), **Presets** and **Settings**. For a Git project the Files tab names the ref and the commit and says how long ago it was fetched, with **Fetch again**. The Settings tab shows where the project comes from and when it was added (found, for a local project), and edits the ref of a Git project. Its **Remove project** button stays locked, with the reason beside it, until no execution of the project runs and you type the project's name; the text above it says what goes, which for a local project is its folder, files included.
- **Executions** lists the project's executions live, newest first, in a table: **Status**, **Name**, **Scope**, **Commit**, **Started**, **Duration** and **Result**. A filter narrows it by name or by the status word shown. Each row has icon buttons: **Open**, **Stop** while it runs, and **Report** and **Remove** once it has finished. Above the table, a line says how many finished executions are kept, of how many. **Stop** opens a dialog that says what happens to the scenarios that run, wait and have finished, and one click there stops the execution. **Remove** asks first, and says that the execution's report goes with it.
- **An execution's state** reads `PASSED` on the pages where the API and `sauron run` say `COMPLETE`, and `CANCELLED` where they say `STOPPED`; the other states read the same.
- **New execution** starts an execution in the [three steps](#starting-an-execution) below, and asks before you leave it with unused choices.
- **An execution**, **a feature** and **a scenario** show their steps and outcome live, a scenario run with a preset marked `preset: <name>`, and an execution can be stopped: the scenarios that still wait then end `CANCELLED`, as the ones that run do. A feature whose own tag names a preset shows it as its **Feature preset**; each of its scenarios is marked with the preset it runs with, and one whose own tag names another is also marked `overrides <name>`. An execution's page names its project in the breadcrumb and shows its ref and commit and how much of the project it runs, as `All 5 files, 27 scenarios`. Its **Report** button is shown locked until the execution ends, then opens **Access the report**: a Git project's URI on the branch the execution ran and again pinned at its commit (a local project's folder) and the report directory's path, each with a button that copies it. Its **Retry** button opens [New execution filled from it](#retrying-an-execution), and **Remove** asks first. An `ERRORED` execution shows, in place of its counts, a banner chosen by the kind of error: Sauron stopped while it ran, the run could not be started, the project could not be read, or an error Sauron did not expect; it gives the error's text and what to do.
- **Logs** and **traces** show a scenario's log lines and its trace, and refresh while it runs.
- **The vocabulary** lists the sentences, the placeholder types, the types each project adds in its index, under **Project types**, which a choice of project narrows, and the dynamic values.
- **The configuration** shows the configuration the app runs on, with a sensitive value masked, and the home. How many executions are kept is one row, **Executions kept**, whose note gives the age past which one is removed. **The plugins** shows each declared plugin.

## Starting an execution {#starting-an-execution}

Opening **New execution** on a Git project fetches its ref. Validation, the scenarios offered and the run all use that commit, which the page shows once the project validates and the execution records. When the project does not validate, **Check again** validates it again at that commit; a later commit is read when **New execution** is opened again.

1. **Scope.** The project is the one whose page you came from. You name the execution, unique among the project's kept executions; the name follows the project's until you edit it, with ` 2`, ` 3` added when a kept execution has it. Optionally, a description of at most 280 characters. The project's scenarios follow, one row each, grouped by feature file: everything is selected by default. Each feature file shows how many of its scenarios are selected, or its number of problems when it does not validate; a scenario shows its tags, its feature's included, and its own problems. A search over scenario names and file paths, the tags, which show a scenario carrying any tag pressed, and **Show**, which is **All** or **Selected**, narrow the rows; narrowing hides rows and never deselects them. **Select all shown** selects the rows shown, **Select none** selects nothing, and **Only these N**, shown while a search or a tag narrows the rows, keeps only the N rows shown. Past 12 files the list is paged, and the search looks in every file. Under the rows the step says what is selected, as `25 of 27 scenarios selected, in 5 files`. A scenario opens in place to be read. Problems in the [index and values files](@/reference/configuration.md#project-files), or in a selected feature file, keep **Next** locked, and so does an empty selection; the reason is written beside it. The index and values files are never selectable, so for a problem in one the reason is `Fix index.yaml to continue`. A problem in an unselected file is only a notice, and the step then says `Every selected file is valid.` Picking a problem opens the scenario that holds it at its line, or its whole file when no scenario does.
2. **Parameters.** The server finds the parameters the selected scenarios read as [dynamic values](@/reference/language.md#dynamic-values), each an input of its type, empty unless a [retry](#retrying-an-execution) fills it. Left empty, a parameter is not sent, so each scenario reads its preset's value, else the [shared value](#projects), else the default, in the order of [Parameters](@/reference/configuration.md#parameters); under the input, the step lists the value each preset of the selection sets and the project's, and says that an empty field leaves each scenario its value. A value typed overrides them all, for every scenario. Only a parameter no preset, shared value or default gives a value is required: the step says so under its input as soon as it opens, and **Next** stays locked, with how many parameters still need a value written beside it. A value is checked as [Parameters](@/reference/configuration.md#parameters) says, and the server refuses the request naming the parameter. A change made here is for this execution and never saved, to the project or to a preset. When the project has presets, the step first groups the selected scenarios by the preset they run with, with **No preset** for the others; the icon button beside a preset opens its values, read-only, each parameter of the selection it leaves unset marked **Not set by this preset**. The step also sets the maximum concurrency.
3. **Confirm** sums up the choices, and **Start** validates the project and starts the execution.

### Retrying an execution {#retrying-an-execution}

**Retry**, on the page of a finished execution (`PASSED`, `FAILED`, `ERRORED` or `CANCELLED`), opens **New execution** filled from it ({{ <ref id="REQ-F-018.7" /> }}):

- **The name** is the finished execution's, with ` 2`, ` 3` added while a kept execution has it.
- **The scenarios** are the ones it selected, sent as it listed them unless the selection is changed. One that no longer exists at the commit fetched is dropped from the selection, and the Scope step says which.
- **The parameter values** are filled in with the ones its scenarios read, and each can be edited; sent as they are, they win over the presets, the shared values and the defaults. A value its scenarios with no preset read is taken as given only when every preset's scenarios that read the parameter read it too, so a value a preset gave is not resent and the preset still applies. A parameter the selected scenarios no longer read is left out.
- **The maximum concurrency and the description** are its own; its tags are not copied.

[`sauron retry execution`](@/reference/commands.md#sauron-retry) retries one from a terminal by the same rules, and names it `<name>-retry-1` unless told otherwise.

The new execution runs at the project's current commit, not the one the finished execution read. Every choice can still be changed before **Start**. A retry of an execution removed since shows the page-not-found page.

## The API {#the-api}

The pages read and change everything through the web app's API, under `/api/v1`. Its contract is the OpenAPI 3.1 document [openapi.yaml](../../api/web/v1/openapi.yaml): every endpoint, its bodies, its error codes and the event stream.

## What's next

- [The web app's container](@/concepts/architecture/containers.md#web-app)
- [Configuration](@/concepts/configuration.md#what-a-command-needs), for what the web app and each command need
- [Signals](@/reference/commands.md#signals)
- [AI agents](@/concepts/ai-agents.md), for the tools an AI agent calls
