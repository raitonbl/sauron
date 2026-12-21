+++
title = "AI agents"
description = "How an AI agent lists and calls Sauron's operations as MCP tools: where it reaches them, which tools there are, how it waits for an execution and how it writes feature files."
weight = 80

[extra]
kind = "concept"
audience = ["operator", "developer"]
+++


An *AI agent*, a program driven by a language model, reaches Sauron's operations as tools over *MCP*, the Model Context Protocol: it lists Sauron's projects, validates and starts executions, waits for them and reads their scenarios and logs, the same operations the [web app](@/concepts/web-app.md) offers. Each tool runs the same operation as the web app's API, so a tool and its page never differ. [Connect an MCP client](@/tasks/connect-an-mcp-client.md) shows how to connect an agent.

## Where an agent reaches the tools {#where}

Sauron serves the same tools in two ways.

- **Over HTTP, while the web app runs.** `sauron serve` serves the tools at `http://127.0.0.1:<port>/mcp`, on the web app's port, 7878 unless set. Each request stands alone: the server keeps no session. `/mcp` follows the web app's rules ([How it is reached](@/concepts/web-app.md#how-it-is-reached)): loopback only, the names `127.0.0.1` and `localhost` with the port, no request from another site's page, and a JSON body. It asks for no credential, as the API does.
- **Over standard input and output, with `sauron mcp`.** The agent starts [`sauron mcp`](@/reference/commands.md#sauron-mcp), which serves the same tools without the web app and listens on nothing. It refuses to start while a Sauron server answers on the port, and names the address to use instead: `a Sauron server is running; connect your agent to http://127.0.0.1:7878/mcp`. It ends when the agent closes its input. The executions it starts run in it and end with it; it keeps none, so the web app never lists them. A server started after it runs alongside it: the two share the home's projects but no executions.

Both need what the web app needs: the repository's token and an engine, from the configuration ([What a command needs](@/concepts/configuration.md#what-a-command-needs)). The agent's own settings hold no token.

## The tools {#the-tools}

A list tool takes `offset` and `limit`, both optional, and returns `items` and `total`. `read_scenario_log` returns at most 1,000 lines when `limit` is absent and refuses a `limit` above 10,000. A tool's error is its result, marked as an error, holding the code and the message the API would return, secret values masked.

| Tool | What it does |
|---|---|
| `get_info` | Sauron's version, its home folder and the configured repository and engine. |
| `get_vocabulary` | Every sentence a feature file may use, as the [vocabulary document](@/reference/vocabulary-document.md). |
| `list_plugins` | The plugins Sauron launched, with their settings; a sensitive setting has no value. |
| `list_projects` | The projects in Sauron's home, each with its latest execution, how many executions it keeps and how many of them run. |
| `get_project` | One project, with its path and when it was added; for a local project, when its folder was last changed. |
| `add_project` | Clones a Git repository into Sauron's home as a project. |
| `fetch_project` | Fetches a Git project's ref and resets its clone to it, discarding the preset files written in it. |
| `update_project` | Switches a Git project to another branch, tag or commit and resets its clone to it. |
| `remove_project` | Removes a project, its folder and its kept executions. Acts at once. |
| `read_project_file` | A text file of a project, by its path in it: a feature file, directly in it or one folder down, the index, the values file or a preset file. |
| `list_project_parameters` | The parameters a project's scenarios use, with their type, default and shared value. |
| `list_project_presets` | A project's [presets](@/concepts/units-of-test.md#presets): each one's file, tag, values and how many scenarios its tag names. |
| `create_project_preset` | Writes a new preset file, `<name>.preset.yaml`, in the project. |
| `update_project_preset` | Renames a preset, replaces its values, or both. |
| `remove_project_preset` | Deletes a preset's file. Acts at once. |
| `validate` | Checks a project's feature files without running them. |
| `start_execution` | Starts an execution of a project's scenarios, against the real repository and engine. |
| `get_execution` | An execution, with its state and how many scenarios are in each state. |
| `list_executions` | The kept executions, by project and state. |
| `wait_execution` | Waits for an execution, as [below](#waiting). |
| `cancel_execution` | Cancels a running execution: its scenarios stop and clean up. Acts at once. |
| `delete_execution` | Deletes a finished execution and its report directory. Acts at once. |
| `list_features` | An execution's feature files, with their scenarios' states. |
| `list_scenarios` | An execution's scenarios, with their state, error and current step. |
| `read_scenario_log` | A scenario's log lines, in the order they were written. |

The tools that only read are marked read-only.

## Waiting for an execution {#waiting}

An execution runs for minutes, longer than an agent's client lets one tool call last. `wait_execution` takes the execution's id and a timeout in seconds, 30 when it is absent or 0, at most 50; a longer or negative one is refused. It returns the execution at the first of three moments: its state changes, it ends, or the timeout passes. A timeout is no error: the agent reads the state and calls again. An execution that has already ended is returned at once, and a deleted one is an error.

When the agent's call carries a progress token, the tool reports progress while it waits: how many scenarios have finished, out of how many, after each scenario's change of state.

## How an agent writes feature files {#writing-feature-files}

Sauron writes no feature file. Where the agent writes one depends on the [project](@/concepts/projects.md#local-and-git):

- **A local project** is its folder in Sauron's home. `get_project` returns its path, and the agent writes `.feature` files there or in a folder one level down, which a tool names by its path, `sub/a.feature`; `get_info` returns the home, so the agent can make a new local project's folder, with its index file, under `projects`.
- **A Git project's** path is Sauron's clone, which `fetch_project` and `update_project` reset. The agent edits its own checkout of the repository, pushes, then calls `fetch_project` so that the clone holds the change.
- **A preset** is written with the preset tools, in a local project's folder or a Git project's clone, as the web app's [Presets tab](@/concepts/web-app.md#projects) does: a Git project's preset files are never committed, and a fetch discards them. A preset that scenarios use may be renamed or removed; `list_project_presets` says how many use it, and those scenarios then run on the shared values.

## Acting without confirmation {#acting-without-confirmation}

An agent acts as the user who started Sauron. `remove_project`, `delete_execution`, `remove_project_preset` and `cancel_execution` act at once, and `fetch_project` and `update_project` reset a clone, with no confirmation from Sauron: a server that keeps no session cannot ask you. `remove_project`, `delete_execution` and `remove_project_preset` are marked destructive, and the other tools that change something are not marked read-only, so a client can ask you before it calls one. Whether it asks is the agent's setting. [Another account, program or AI agent on the computer uses Sauron's local interfaces](@/specification/security/threats.md#thr-010) describes the risk.

## The Sauron skill {#the-sauron-skill}

Sauron publishes a skill for Claude, `sauron-cli-project-management`: the steps an agent follows to lay out a project, write its scenarios from the vocabulary `get_vocabulary` returns, give them values and presets, validate them, and start and follow an execution. It uses these tools, or the `sauron` command line when they are not connected, and asks before an execution or a tool that acts at once. It states no sentence and few facts: it links the page that holds each one. [Install the Sauron skill](@/tasks/install-the-sauron-skill.md) installs it.

## What's next

- [Connect an MCP client](@/tasks/connect-an-mcp-client.md)
- [Install the Sauron skill](@/tasks/install-the-sauron-skill.md)
- [Web app](@/concepts/web-app.md)
- [sauron mcp](@/reference/commands.md#sauron-mcp)
