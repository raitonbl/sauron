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

Once the server listens, it opens that address in the default browser. `--no-browser` leaves the browser closed. When the browser cannot be opened, the web app logs the warning `the browser cannot be opened: open the printed address` and keeps running. The address is always printed, so you can open it yourself.

## How it is reached {#how-it-is-reached}

- **Where it listens.** On the loopback interface only, on port 7878 unless [`--port`](@/reference/commands.md#sauron) or [`web.port`](@/reference/configuration.md#web) names another, from 1 to 65535; the flag wins over the key. The port stays the same at each start, so the address can be bookmarked. When another program already uses the port, the web app does not start, never falls back to another port, and fails with `the web app cannot start: port <port> of 127.0.0.1 is in use; choose another with --port or web.port`.
- **Who may reach it.** Only the computer it runs on can reach the web app, and any account or program on that computer can use it.
- **Who may ask.** The server answers only to the names `127.0.0.1` and `localhost` with its port, and refuses a request that comes from another site's page. A request that changes state (`POST`, `PATCH`, `PUT` or `DELETE`) and has a body must send it as `application/json`, else it is refused with the status 415, so another site cannot send it as a simple cross-origin request. The pages load nothing from another host.
- **What it needs.** The same as `run` takes from the configuration: the repository's token and an engine. It takes the parameters of an execution from the execution's own request, never from the environment.
- **How it stops.** On a signal, as [Signals](@/reference/commands.md#signals) says.

## The work directory {#work-directory}

The web app runs only the collections of one folder, its work directory: [`web.work_directory`](@/reference/configuration.md#web), by default the `collections` folder of Sauron's home ([`home`](@/reference/configuration.md#home), `~/.sauron` unless set), so `~/.sauron/collections`.

- **A collection** is each directory directly inside it, and its name is the directory's name. The list leaves out hidden directories (a name that starts with `.`), files and symbolic links, and nothing deeper is listed; a request may still name a hidden directory, or a symbolic link to a directory that stays inside the work directory.
- **It is made when the web app starts,** with its parents, when it is missing. When the key names a file or the folder cannot be made, the web app does not start: `web.work_directory: the work directory cannot be made: mkdir <dir>: not a directory`, the system's reason at the end.
- **The picker.** A new execution chooses its collection from the list of the work directory's collections, sorted by name, and the request carries the collection's name, never a path. A browser never gives a page a folder's full path, which is why the list comes from the server.
- **A name is resolved inside the work directory,** and nothing can lead out of it. A name that holds `/` or `\`, or is `.` or `..`, is refused as `a collection's name, not a path`. A name that matches nothing is refused as `no such collection`, a file as `not a directory`, and the collection's own symbolic link that leads outside, or an entry that cannot be read, as `cannot be opened inside the work directory`. Every file of a collection is read inside the work directory too: a feature file that leads outside through a symbolic link, at any depth and through any number of links, cannot be read, and the validation reports it as a problem of that file.
- **An execution** shows both its collection's name and its absolute path, `<work directory>/<name>`.
- **The report directory** is a folder the server makes for each execution when it creates it, in the system's temporary folder (`sauron-report-` and random digits), readable by your user only. A request never names it, and one that does is refused. Deleting the execution deletes its folder; when the folder cannot be deleted, the execution stays, and deleting it again tries again.
- **On the command line,** `sauron run` and `sauron validate` still take any path, a feature file or a collection, wherever it is ([Commands](@/reference/commands.md)).

## The pages {#the-pages}

- **Executions** lists the executions live, with the choice to stop one or delete one, and shows a finished one's report.
- **A new execution** takes a collection of the [work directory](#work-directory) and the configuration of the execution, and validates the collection before the execution is created.
- **An execution** shows its features and scenarios live, lets you cancel it, and shows where its collection and its report are: both absolute paths, each to copy.
- **A feature** and **a scenario** show their steps and outcome, live.
- **Logs** and **traces** show a scenario's log lines and its trace, and refresh while the scenario waits or runs.
- **The vocabulary** lists the sentences, and **the vocabulary types** the placeholder types and dynamic values.
- **The configuration** shows the configuration the app runs on, with a sensitive value drawn `****`.
- **The plugins** shows each declared plugin.

## The API {#the-api}

The pages read and change everything through the web app's API, under `/api/v1`. Its contract is the OpenAPI 3.1 document [openapi.yaml](../../api/web/v1/openapi.yaml): every endpoint, its parameters, request and response bodies, the error body and its codes, and the event stream with each of its events. The tests check every sample request, response and event against it.

## What's next

- [The web app's container](@/concepts/architecture/containers.md#web-app)
- [Configuration](@/concepts/configuration.md#what-a-command-needs), for what the web app and each command need
- [Signals](@/reference/commands.md#signals)
