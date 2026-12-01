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

## The work directory {#work-directory}

The web app runs only the collections of one folder, its work directory: [`web.work_directory`](@/reference/configuration.md#web), by default the `collections` folder of Sauron's home ([`home`](@/reference/configuration.md#home), `~/.sauron` unless set), so `~/.sauron/collections`.

- **A collection** is each directory directly inside it, and its name is the directory's name. The list leaves out hidden directories (named `.…`), files, symbolic links and anything deeper; a request may still name a hidden directory, or a symbolic link that stays inside.
- **It is made when the web app starts,** with its parents, when it is missing. When the key names a file or the folder cannot be made, the web app does not start: `web.work_directory: the work directory cannot be made: mkdir <dir>: not a directory`, the system's reason at the end.
- **The list** of collections is sorted by name, each with the number of `.feature` files directly inside it, counted unread. A request names a collection, never a path: a browser never gives a page a folder's full path.
- **A file's text** is read one file at a time, by its name: a feature file a run of the collection reads, or its parameters file, secret values masked. Any other path is refused, as is a file over 1 MiB.
- **A name is resolved inside the work directory,** and nothing can lead out of it. A name that holds `/` or `\`, or is `.` or `..`, is refused as `a collection's name, not a path`. A name that matches nothing is refused as `no such collection`, a file as `not a directory`, and the collection's own symbolic link that leads outside, or an entry that cannot be read, as `cannot be opened inside the work directory`. Every file of a collection is read inside the work directory too: a feature file that leads outside through symbolic links, at any depth and through any number of links, cannot be read, and validation reports it as a problem of that file.
- **The report directory** is a folder the server makes for each execution when it creates it, in the system's temporary folder (`sauron-report-` and random digits), readable by your user only. A request never names it, and one that does is refused. Deleting the execution deletes its folder; when that fails, the execution stays, and deleting it again retries.
- **On the command line,** `sauron run` and `sauron validate` still take any path, a feature file or a collection, wherever it is ([Commands](@/reference/commands.md)).

## The pages {#the-pages}

- **Executions** lists the executions live, each with its description and tags, with the choice to stop one or delete one, and shows a finished one's report. Clicking a tag lists only the executions that carry it; the tag is kept in the address, and a chip clears it.
- **New execution**, a page with its own address, starts an execution in the [four steps](#starting-an-execution) below, and asks before you leave it with unused choices.
- **An execution** shows its description, tags, features and scenarios live, lets you cancel it, and shows its collection's name and where its collection (`<work directory>/<name>`) and its report are: both absolute paths, each to copy.
- **A feature** and **a scenario** show their steps and outcome, live.
- **Logs** and **traces** show a scenario's log lines and its trace, and refresh while the scenario waits or runs.
- **The vocabulary** lists the sentences, and **the vocabulary types** the placeholder types and dynamic values.
- **The configuration** shows the configuration the app runs on, with a sensitive value drawn `****`.
- **The plugins** shows each declared plugin.

## Starting an execution {#starting-an-execution}

1. **Collection.** You choose a collection and name the execution, unique among the live executions; the name follows the collection's until you edit it, with ` 2`, ` 3` added when a listed execution has it. Optionally, up to five tags, each 1 to 32 lowercase letters, digits and `-`, none twice, and a description of at most 280 characters.
2. **Files.** Each feature file shows its number of scenarios, or of problems when it does not validate, and its text on request. The [parameters file](@/reference/configuration.md#parameters-file) is listed too, and its problems keep **Next** disabled. **Check again** validates the collection once more.
3. **Parameters.** The server finds the parameters the scenarios read as [dynamic values](@/reference/language.md#dynamic-values), each an input of its type with its default filled in. The page checks a value against its type, save its `pattern`, which only the server checks; the server checks it all and refuses the request naming the parameter ([how a value is checked](@/reference/configuration.md#parameters-file)). One the collection does not use is dropped. The step also sets the maximum concurrency.
4. **Confirm** sums up the choices, and **Start** validates the collection and starts the execution.

## The API {#the-api}

The pages read and change everything through the web app's API, under `/api/v1`. Its contract is the OpenAPI 3.1 document [openapi.yaml](../../api/web/v1/openapi.yaml): every endpoint, its parameters, request and response bodies, the error body and its codes, and the event stream with each of its events. The tests check every sample request, response and event against it.

## What's next

- [The web app's container](@/concepts/architecture/containers.md#web-app)
- [Configuration](@/concepts/configuration.md#what-a-command-needs), for what the web app and each command need
- [Signals](@/reference/commands.md#signals)
