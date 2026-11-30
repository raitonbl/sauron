+++
title = "Web app"
description = "The web app sauron serves with no command: where it listens, how its token admits only you, what it needs, how it stops, and the pages it shows."
weight = 60

[extra]
kind = "concept"
audience = ["operator"]
+++


`sauron` with no command loads the configuration, starts the web app and prints its address on the output:

```text
http://127.0.0.1:<port>/?token=<token>
```

## How it is reached {#how-it-is-reached}

- **Where it listens.** On the loopback interface only, on a free port. The token is new at each start.
- **The token.** You open the printed address in a browser. The first request swaps the token for a cookie that is scoped to that port, and removes it from the address bar and the history. The token stays valid while the process lives, and the API refuses a request that has no cookie.
- **Who may ask.** The server answers only to the names `127.0.0.1` and `localhost` with its port, and refuses a request that comes from another site's page. The pages load nothing from another host.
- **What it needs.** The same as `run` takes from the configuration: the repository's token and an engine. It takes the parameters of an execution from the execution's own request, never from the environment.
- **How it stops.** On a signal, as [Signals](@/reference/commands.md#signals) says.

## The work directory {#work-directory}

The web app runs only the collections of one folder, its work directory: [`web.work_directory`](@/reference/configuration.md#web), by default the `collections` folder of Sauron's home ([`home`](@/reference/configuration.md#home), `~/.sauron` unless set), so `~/.sauron/collections`.

- **A collection** is each directory directly inside it, and its name is the directory's name. The list leaves out hidden directories (a name that starts with `.`), files and symbolic links, and nothing deeper is listed; a request may still name a hidden directory, or a symbolic link to a directory that stays inside the work directory.
- **It is made when the web app starts,** with its parents, when it is missing. When the key names a file or the folder cannot be made, the web app does not start: `web.work_directory: the work directory cannot be made: mkdir <dir>: not a directory`, the system's reason at the end.
- **The picker.** A new execution chooses its collection from the list of the work directory's collections, sorted by name, and the request carries the collection's name, never a path. A browser never gives a page a folder's full path, which is why the list comes from the server.
- **A name is resolved inside the work directory,** and nothing can lead out of it. A name that holds `/` or `\`, or is `.` or `..`, is refused as `a collection's name, not a path`. A name that matches nothing is refused as `no such collection`, a file as `not a directory`, and a symbolic link that leads outside, the collection's own or one of its feature files', or an entry that cannot be read, as `cannot be opened inside the work directory`.
- **An execution** shows both its collection's name and its absolute path, `<work directory>/<name>`.
- **The report directory** stays any path you give.
- **On the command line,** `sauron run` and `sauron validate` still take any path, a feature file or a collection, wherever it is ([Commands](@/reference/commands.md)).

## The pages {#the-pages}

- **Executions** lists the executions live, with the choice to stop one or delete one.
- **A new execution** takes a collection of the [work directory](#work-directory) and the configuration of the execution, and validates the collection before the execution is created.
- **An execution** shows its features and scenarios live, and lets you cancel it.
- **A feature** and **a scenario** show their steps and outcome, live.
- **Logs** and **traces** show a scenario's log lines and its trace, and refresh while the scenario waits or runs.
- **The vocabulary** lists the sentences, and **the vocabulary types** the placeholder types and dynamic values.
- **The configuration** shows the configuration the app runs on, with a sensitive value drawn `****`.
- **The plugins** shows each declared plugin.

## What's next

- [The web app's container](@/concepts/architecture/containers.md#web-app)
- [Configuration](@/concepts/configuration.md#what-a-command-needs), for what the web app and each command need
- [Signals](@/reference/commands.md#signals)
