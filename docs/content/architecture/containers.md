+++
title = "Containers"
description = "Inside sauron: the CLI, the plugin processes it starts, the vocabulary page it writes or serves, and the report directory a run writes."
weight = 2

[extra]
kind = "view"
audience = ["product-owner", "operator", "developer", "plugin-author", "security"]
level = "overview"
view = "c2"
diagram = "c2-containers"

[[extra.elements]]
id = "ctr.cli"
name = "sauron CLI"
type = "Container"
technology = "Go"
does = "The sauron binary. It loads the configuration, runs, validates and lists the sentences of scenarios, drives the Git host, the engine and the built-in tools, starts the plugins, and writes the report of a run."
source = "cli/README.md#architecture"

[[extra.elements]]
id = "ctr.plugin"
name = "Plugin process"
type = "Container"
technology = "Go, plugin-sdk, go-plugin over gRPC"
does = "A plugin binary built with plugin-sdk. The CLI starts it as a child process with none of its own environment and calls the operations behind the sentences it declares."
source = "cli/README.md#plugins-internalintegrationplugin"

[[extra.elements]]
id = "ctr.vocabulary"
name = "Vocabulary page"
type = "Container"
technology = "HTML, CSS, JavaScript, in a browser"
does = "One self-contained HTML file with its CSS, its script and the vocabulary document inside. It loads nothing from anywhere else and draws the sentences, types and dynamic values in the browser."
source = "cli/README.md#the-vocabulary"

[[extra.elements]]
id = "ctr.report"
name = "Report directory"
type = "Container (folder)"
technology = "YAML, text, OTLP JSON Lines, ECS JSON Lines"
does = "The folder a run writes as it goes: the run's overview.yaml, traces.jsonl and logs.jsonl and, per scenario, overview.yaml, bdd.txt, traces.jsonl and logs.jsonl. What a script reads."
source = "cli/README.md#report-directory"
+++

{{ <diagram src="c2-containers" alt="Inside the sauron boundary: the sauron CLI, the plugin process, the vocabulary page and the report directory. The operator runs the CLI, reads the vocabulary page in a browser and reads overview.yaml with a script. The CLI starts and calls the plugin process, which sends back its spans and log lines; it writes or serves the vocabulary page and writes the report directory. Outside, the CLI changes GitHub and GitLab, starts and follows workflows on GitHub Actions, GitLab CI and Argo Workflows, downloads files and packages from file servers and registries, reads image manifests and configs from registries, runs containers with Docker or Podman and exports traces to the optional OpenTelemetry collector." /> }}

{% <takeaways> %}
- One binary, the `sauron` CLI, does the work; everything else it starts, writes or serves.
- A plugin is a process of its own, which the CLI starts and calls over gRPC.
- A run leaves a report directory for scripts; `sauron vocabulary` leaves a page for people.
{% </takeaways> %}

## Legend

The diagram's legend gives the shapes: a person, a container of `sauron`, an external system, and an external system used only when configured. The dashed box is the boundary of `sauron`, the system of [System context](@/architecture/context.md). An arrow reads from its tail to its head, with the technology in brackets. The table at the end of the page defines each container once.

## Relationships

| From | To | What | How |
|---|---|---|---|
| {{ <ref id="ctx.operator" /> }} | {{ <ref id="ctr.cli" /> }} | Runs `run`, `validate` and `vocabulary`; sends signals to | CLI |
| {{ <ref id="ctx.operator" /> }} | {{ <ref id="ctr.vocabulary" /> }} | Reads | browser |
| {{ <ref id="ctx.operator" /> }} | {{ <ref id="ctr.report" /> }} | Reads `overview.yaml` with a script | YAML |
| {{ <ref id="ctr.cli" /> }} | {{ <ref id="ctr.plugin" /> }} | Starts with none of its environment; calls | go-plugin, gRPC |
| {{ <ref id="ctr.plugin" /> }} | {{ <ref id="ctr.cli" /> }} | Sends its spans and its log lines to | OTLP, stderr |
| {{ <ref id="ctr.cli" /> }} | {{ <ref id="ctr.vocabulary" /> }} | Writes to a file, or serves on `--addr` | HTML |
| {{ <ref id="ctr.cli" /> }} | {{ <ref id="ctr.report" /> }} | Writes as the run goes | files |
| {{ <ref id="ctr.cli" /> }} | {{ <ref id="ctx.github" /> }}, {{ <ref id="ctx.gitlab" /> }} | Changes branches, commits and merge requests | HTTP |
| {{ <ref id="ctr.cli" /> }} | {{ <ref id="ctx.githubactions" /> }}, {{ <ref id="ctx.gitlabci" /> }}, {{ <ref id="ctx.argo" /> }} | Starts workflows, triggers jobs that wait for a person; follows workflows, jobs, logs and artifacts | HTTP; REST API for Argo |
| {{ <ref id="ctr.cli" /> }} | {{ <ref id="ctx.artifacts" /> }} | Downloads files and packages and reads image manifests and configs from | HTTP |
| {{ <ref id="ctr.cli" /> }} | {{ <ref id="ctx.container" /> }} | Runs containers with | docker or podman CLI |
| {{ <ref id="ctr.cli" /> }} | {{ <ref id="ctx.collector" /> }} | Exports traces to | OTLP |

## Notes

**The plugin is a process.** The system context shows a plugin as a system outside `sauron`; here it is the process the CLI runs it in. Every command that needs the sentences, `run`, `validate` and `vocabulary`, starts every declared plugin and reads its sentences; only `run` sends it its settings. The plugin's spans travel back to the CLI, which writes them with its own, and its log lines on stderr are logged by the CLI's logger.

**The vocabulary page is its own container.** `sauron vocabulary --format html` writes it to a file, or, with no file, serves it on `--addr`, loopback on a free port by default, and answers only `GET /`. The page loads nothing from anywhere else: the document is inside it, and the page generates its JSON and YAML downloads itself.

**The report directory is the run's machine output.** What `run` prints is for people; a script reads `overview.yaml`. The files are rewritten as the run goes, so a run that stops leaves what it reached. Nothing that may be secret is written: no parameter, the configuration without tokens, passwords or plugin settings, and the configuration's secrets masked as `***`.

**Only `run` reaches the outside systems.** `validate` and `vocabulary` call no Git host or engine and need no credentials.

{% <deep title="Where the notes come from"> %}
The CLI README: [Commands and flags](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#commands-and-flags), [Report directory](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#report-directory), [The vocabulary](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-vocabulary), [Telemetry](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#telemetry) and [Plugins](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#plugins-internalintegrationplugin); the SDK README's [Protocol](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#protocol).
{% </deep> %}

## Zoom

- The CLI, in three views: [the run pipeline](@/architecture/components/cli-run-pipeline.md), from the command to the report; [the integration](@/architecture/components/cli-integration.md), the language and the providers; [the plugin host](@/architecture/components/plugin-host.md), the CLI's side of the plugins.
- The plugin process: [the plugin SDK](@/architecture/components/plugin-sdk.md).
- Behaviour over time: [a run](@/architecture/runtime/a-run.md), [a step](@/architecture/runtime/a-step.md), [a plugin call](@/architecture/runtime/a-plugin-call.md), [drain and cancel](@/architecture/runtime/drain-and-cancel.md).
