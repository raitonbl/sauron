+++
title = "Web app"
description = "The web app sauron serves with no command: where it listens, how its token admits only you, what it needs, how it stops, and the pages it shows."
weight = 90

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

## The pages {#the-pages}

- **Executions** lists the executions live, with the choice to stop one or delete one.
- **A new execution** takes the feature files and the configuration of the execution, and validates them before the execution is created.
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
