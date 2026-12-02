+++
title = "Web app"
description = "The web app sauron serves with no command: where it listens, who may reach it, what it needs, how it stops, the pages it shows, and the contract of its API."
weight = 60

[extra]
kind = "concept"
audience = ["operator"]
+++


`sauron` with no command loads the configuration, starts the web app and prints its address on the output:

```text
http://127.0.0.1:7878/
```

Once the server listens, it opens that address in the default browser, unless `--no-browser` is given. When the browser cannot be opened, the web app logs `the browser cannot be opened: open the printed address` and keeps running; the address is always printed.

## How it is reached {#how-it-is-reached}

- **Where it listens.** On the loopback interface only, on port 7878 unless [`--port`](@/reference/commands.md#sauron) or [`web.port`](@/reference/configuration.md#web) names another, from 1 to 65535; the flag wins over the key. When another program already uses the port, the web app does not start, never tries another, and fails with `the web app cannot start: port <port> of 127.0.0.1 is in use; choose another with --port or web.port`.
- **Who may reach it.** Only the computer it runs on can reach the web app, and any account or program on that computer can use it.
- **Who may ask.** The server answers only to the names `127.0.0.1` and `localhost` with its port, and refuses a request that comes from another site's page. A request that changes state (`POST`, `PATCH`, `PUT` or `DELETE`) with a body must send it as `application/json`, else it is refused with 415, so no other site can send it as a simple cross-origin request. The pages load nothing from another host.
- **What it needs.** As `run`: the repository's token and an engine. An execution's parameters come from its own request, never the environment.
- **How it stops.** On a signal, as [Signals](@/reference/commands.md#signals) says.

## Projects {#projects}

The web app runs **projects**, and keeps every one in Sauron's home: [`SAURON_HOME`](@/reference/configuration.md#home), `~/.sauron` unless set. Its configuration page shows the home, read-only. A project is a folder directly inside `<home>/projects/`, and its name is the folder's name; the executions of the web app live in `<home>/executions/<project>/<execution-id>/`, each with its record, its [report directory](@/reference/report-directory.md) and, for a Git project, its checkout.

- **A local project** is a folder of `<home>/projects/` that holds an [index file](@/reference/configuration.md#index-file) (`index.yaml` or `index.json`). The list finds it by itself, and nothing registers it; its description and tags are read from the index each time. A hidden folder (named `.…`) is not listed.
- **A Git project** is a clone that you add from a Git repository: its URI, a ref (a branch, a tag or a commit, `main` by default) and the folder of the repository that holds the project, which you pick in a tree of the fetched repository. The name, description and tags are then filled in from the folder's index and may be changed; the name is fixed once added, and one already taken is refused. Sauron clones and fetches with the git installed on the machine, so the machine's credential helpers and SSH configuration apply and Sauron holds no credential. Any URI git accepts is passed to it as given, apart from one that starts with `-` or an `http` or `https` one with a user name or password in it ([Threat model](@/concepts/threat-model.md)).
- **A folder with `.git` and no mark of Sauron's** is a local project: it is never fetched or reset.
- **The ref** of a Git project is a property of the project, edited on its settings page; the URI and the folder cannot be. The project's executions are kept. An execution cannot use another ref.
- **A project's feature files** are the `.feature` files directly in its folder (for a Git project, in its folder of the repository), counted unread; subfolders are not read. The list is sorted by name, each project with its number of feature files.
- **A file's text** is read one file at a time, by its name: a feature file, the index or the values file, secret values masked. Any other path is refused, as is a file over 1 MiB. A request names a project and a file, never a path.
- **Nothing can lead out of a project.** A name that holds `/` or `\`, or is `.` or `..`, is refused as `a project's name, not a path`, and a name that matches nothing as `no such project`. A symbolic link that leads outside the project cannot be read, at any depth, even one put in place after the request was checked: validation reports that file, and an execution fails before any scenario runs.
- **A project is removed** from its page, after you type its name to confirm. It is refused while an execution of the project runs. Removing deletes the project's executions, then its folder; for a local project that deletes your files in `<home>/projects/`, and the confirmation says so.
- **A folder that vanishes** takes its history with it: when the web app starts, the executions of a project with no folder and no running execution are deleted, and logged.
- **One web app per home** is assumed, and nothing guards against a second.
- **A project outside the home** cannot run from the web app: move it into `<home>/projects/`, or run it with `sauron run`, which takes any path or Git URI ([Commands](@/reference/commands.md)).

## Executions kept {#executions-kept}

- **The report directory** is the report: the web app generates nothing from it. It lives in the execution's folder in the home, so it survives a restart, and is written while the execution runs. A request never names it, and one that does is refused.
- **Each project keeps a bounded history,** set by [`web.execution_cache.number_of_records`](@/reference/configuration.md#web) (10 unless set) and `web.execution_cache.maximum_duration` (3 days unless set). A finished execution is removed when more than that number of newer ones exist, or when it finished longer ago than that duration. It is checked when an execution finishes, when the web app starts and every hour. A running execution never counts and is never removed.
- **Removing an execution is whole,** whether by that rule, by you or with its project: its record, its report directory and its checkout go. Copy a report out first if it must outlive the limits.
- **A restart interrupts** an execution that had not ended: it becomes ERRORED, with the reason `interrupted: Sauron stopped`, and is never resumed.
- **An execution's name is unique within its project** among the kept executions, running or finished; the name of a removed one is free again.
- **An execution records its parameter values** and, for a Git project, its commit. It keeps no copy of the files: a past execution of a local project shows the folder's current files.
- **A Git execution runs in a worktree of its own,** at the commit it was opened on, so a later fetch never changes the files of a running execution. The worktree is removed with the execution.

## The pages {#the-pages}

- **Home** lists the projects as cards, each with its latest execution, and, above or beside them, **Running now**: the executions that run, in every project. Each card has a **Run** button, and a card or the **Add project** page adds a Git project.
- **A project** shows its description, tags, feature files and executions, with **Run**, its settings (the ref of a Git project), a **Fetch** for a Git project and **Remove**.
- **Executions** lists the executions live, each with its description and tags, with the choice to stop one or delete one. Clicking a tag lists only the executions that carry it; the tag is kept in the address, and a chip clears it.
- **New execution**, a page with its own address, starts an execution in the [three steps](#starting-an-execution) below, and asks before you leave it with unused choices.
- **An execution** shows its description, tags, features and scenarios live, lets you cancel it, and shows its project's name, where the project comes from (the folder, or the Git URI) and its commit. Its **Report** button appears once the execution ends and shows the project's URI and the report directory's path, an absolute path to copy.
- **A feature** and **a scenario** show their steps and outcome, live.
- **Logs** and **traces** show a scenario's log lines and its trace, and refresh while the scenario waits or runs.
- **The vocabulary** lists the sentences, and **the vocabulary types** the placeholder types and dynamic values; a project's own types are not listed, since they apply only to its parameters.
- **The configuration** shows the configuration the app runs on, with a sensitive value drawn `****`, the home, and the number and duration of executions kept.
- **The plugins** shows each declared plugin.

## Starting an execution {#starting-an-execution}

Opening **New execution** on a Git project fetches its ref. Validation, the scenarios offered and the run all use that commit, which the page shows and the execution records; **Fetch again** refreshes it and validates again.

1. **Scope.** The project is the one whose page you came from. You name the execution, unique among the project's kept executions; the name follows the project's until you edit it, with ` 2`, ` 3` added when a kept execution has it. Optionally, up to five tags, each 1 to 32 lowercase letters, digits and `-`, none twice, and a description of at most 280 characters. The project's feature files follow, with their scenarios as a tree you select from: everything is selected by default, and a file or one scenario can be unselected. Each feature file shows its number of scenarios, or of problems when it does not validate, and its text on request. The [index and values files](@/reference/configuration.md#project-files) are listed too. Their problems, and those of a selected feature file, keep **Next** disabled; a problem in an unselected file is only a notice. **Check again** validates the project once more.
2. **Parameters.** The server finds the parameters the selected scenarios read as [dynamic values](@/reference/language.md#dynamic-values), each an input of its type, prefilled from the values file, else with its default. The page checks a value against its type, save its `pattern`, which only the server checks; the server checks it all and refuses the request naming the parameter ([how a value is checked](@/reference/configuration.md#parameters-file)). A change made here is for this execution and never saved. One the scenarios do not use is dropped. The step also sets the maximum concurrency.
3. **Confirm** sums up the choices, and **Start** validates the project and starts the execution.

## The API {#the-api}

The pages read and change everything through the web app's API, under `/api/v1`. Its contract is the OpenAPI 3.1 document [openapi.yaml](../../api/web/v1/openapi.yaml): every endpoint, its parameters, request and response bodies, the error body and its codes, and the event stream with each of its events. The tests check every sample request, response and event against it.

## What's next

- [The web app's container](@/concepts/architecture/containers.md#web-app)
- [Configuration](@/concepts/configuration.md#what-a-command-needs), for what the web app and each command need
- [Signals](@/reference/commands.md#signals)
