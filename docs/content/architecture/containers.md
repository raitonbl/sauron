+++
title = "Containers"
description = "Inside Sauron: the CLI, the plugin processes, the vocabulary page, the report directory and the container runtime; around it, what the CLI touches of each foreign system."
weight = 2

[extra]
kind = "view"
audience = ["product-owner", "operator", "developer", "plugin-author", "security"]
level = "overview"
view = "c2"
diagram = "c2-containers"

[[extra.elements]]
id = "ctr.cli"
name = "Sauron CLI"
type = "Container"
technology = "Go"
does = "The sauron binary. It loads the configuration, runs, validates and lists the sentences of scenarios, drives the Git repository, the engine and the built-in tools, starts the plugins, and writes the report of a run."
source = "cli/README.md#architecture"

[[extra.elements]]
id = "ctr.plugin"
name = "Sauron plugin"
type = "Container"
technology = "Go, plugin-sdk, go-plugin over gRPC"
does = "A plugin process: a binary built with plugin-sdk. The CLI starts it as a child process with none of its own environment, reads its sentences and its settings schema, configures it with its checked settings and calls the operations behind the sentences it declares."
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

[[extra.elements]]
id = "ctr.containerruntime"
name = "Container runtime"
type = "Container"
technology = "Docker or Podman"
does = "Runs the containers a scenario names, on the local engine unless DOCKER_HOST, DOCKER_CONTEXT, CONTAINER_HOST or CONTAINER_CONNECTION names another. The CLI calls the CLI that registries.container.provider names, docker by default or podman, and removes every container it started when the scenario ends."
source = "cli/README.md#configuration"

[[extra.elements]]
id = "ctr.gitrepository"
name = "Git repository"
type = "External container"
technology = "GitHub, GitLab; HTTP API"
does = "The project a scenario changes, on the Git Repository Server: its branches, staged files, commits and merge requests."
source = "cli/README.md#configuration"

[[extra.elements]]
id = "ctr.gitci"
name = "Built-in CI Workflow Engine"
type = "External container"
technology = "GitHub Actions, GitLab CI"
does = "The Git Repository Server's own engine: reacts to Git events and runs the workflows a scenario asserts on, their jobs, logs, artifacts and status."
source = "cli/README.md#configuration"

[[extra.elements]]
id = "ctr.containerregistry"
name = "Container registry"
type = "External container"
technology = "HTTP"
does = "Hosts the images the CI workflows build. Of an image, the CLI reads only the manifest and the config."
source = "cli/README.md#configuration"

[[extra.elements]]
id = "ctr.npmregistry"
name = "npm registry"
type = "External container"
technology = "HTTP"
does = "Hosts the npm packages the CI workflows publish."
source = "cli/README.md#configuration"

[[extra.elements]]
id = "ctr.mavenregistry"
name = "Maven registry"
type = "External container"
technology = "HTTP"
does = "Hosts the Maven packages the CI workflows publish."
source = "cli/README.md#configuration"

[[extra.elements]]
id = "ctr.fileserver"
name = "File server"
type = "External container"
technology = "HTTP"
does = "Serves the files a scenario downloads."
source = "cli/README.md#configuration"
+++

{{ <diagram src="c2-containers" alt="Inside the Sauron boundary: the Sauron CLI, the Sauron plugin, the vocabulary page, the report directory and the container runtime. The operator runs the CLI, reads the vocabulary page in a browser and reads overview.yaml with a script. The CLI starts, configures and calls the plugin, which sends back its spans and log lines; it writes or serves the vocabulary page, writes the report directory and runs containers with the container runtime, which pulls each image from the container registry. In the Git Repository Server boundary, the CLI changes the Git repository and starts and follows workflows on the built-in CI Workflow Engine, which the repository triggers on pushes and merge requests. The CLI starts and follows workflows on the standalone CI Workflow Engine through the Argo Server's REST API; that engine's workflows read the Git repository. In the Artifactory boundary, the CLI reads image manifests and configs from the container registry, resolves and downloads packages from the npm and Maven registries and downloads files from the file server." /> }}

{% <takeaways> %}
- One binary, the Sauron CLI, does the work; everything else in Sauron it starts, writes or serves.
- A plugin is a process of its own, which the CLI starts, configures and calls over gRPC.
- Of each foreign system the CLI touches only a part: the Git repository and its CI, an engine's API, and the registries and file servers of Artifactory.
{% </takeaways> %}

## Legend

The diagram's legend gives the shapes: a person, a container of Sauron, an external system, an external container, and a system boundary. The Sauron boundary is the system of [System context](@/architecture/context.md); the Git Repository Server and Artifactory boundaries open those foreign systems into the parts the CLI touches. The CI Workflow Engine drawn on its own is the standalone engine, Argo Workflows. An arrow reads from its tail to its head, with the technology in brackets. The table at the end of the page defines each container once.

## Relationships

| From | To | What | How |
|---|---|---|---|
| {{ <ref id="ctx.operator" /> }} | {{ <ref id="ctr.cli" /> }} | Runs `run`, `validate` and `vocabulary`; sends signals to | CLI |
| {{ <ref id="ctx.operator" /> }} | {{ <ref id="ctr.vocabulary" /> }} | Reads | browser |
| {{ <ref id="ctx.operator" /> }} | {{ <ref id="ctr.report" /> }} | Reads `overview.yaml` with a script | YAML |
| {{ <ref id="ctr.cli" /> }} | {{ <ref id="ctr.plugin" /> }} | Starts with none of its environment; reads its sentences and settings schema; configures; calls | go-plugin, gRPC |
| {{ <ref id="ctr.plugin" /> }} | {{ <ref id="ctr.cli" /> }} | Sends its spans and its log lines to | OTLP on the go-plugin broker, stderr |
| {{ <ref id="ctr.cli" /> }} | {{ <ref id="ctr.vocabulary" /> }} | Writes to a file, or serves on `--addr` | HTML |
| {{ <ref id="ctr.cli" /> }} | {{ <ref id="ctr.report" /> }} | Writes as the run goes | files |
| {{ <ref id="ctr.cli" /> }} | {{ <ref id="ctr.containerruntime" /> }} | Runs, starts and removes containers with | `docker` or `podman` CLI |
| {{ <ref id="ctr.containerruntime" /> }} | {{ <ref id="ctr.containerregistry" /> }} | Pulls the image of each container from | |
| {{ <ref id="ctr.cli" /> }} | {{ <ref id="ctr.gitrepository" /> }} | Changes branches, commits and merge requests | HTTP |
| {{ <ref id="ctr.cli" /> }} | {{ <ref id="ctr.gitci" /> }} | Starts workflows, triggers jobs that wait for a person; follows workflows, jobs, logs and artifacts | HTTP |
| {{ <ref id="ctr.cli" /> }} | {{ <ref id="ctx.ciengine" /> }} | The same | the Argo Server's REST API |
| {{ <ref id="ctr.cli" /> }} | {{ <ref id="ctr.containerregistry" /> }} | Reads image manifests and configs from | HTTP |
| {{ <ref id="ctr.cli" /> }} | {{ <ref id="ctr.npmregistry" /> }}, {{ <ref id="ctr.mavenregistry" /> }} | Resolves and downloads packages from | HTTP |
| {{ <ref id="ctr.cli" /> }} | {{ <ref id="ctr.fileserver" /> }} | Downloads files from | HTTP |
| {{ <ref id="ctr.gitrepository" /> }} | {{ <ref id="ctr.gitci" /> }} | Triggers workflows on pushes and merge requests | the CI's doing |
| {{ <ref id="ctx.ciengine" /> }} | {{ <ref id="ctr.gitrepository" /> }} | Its workflows read the project at the ref Sauron passes | the CI's doing |

## Notes

**The CI's doing.** The last two relationships are the CI's, not Sauron's. Sauron asserts on the first: a Git-only sentence checks that the last Git event triggered a workflow, or none. For the second, Sauron passes the Git ref to an Argo workflow in the parameter that `refParameter` names. The engines publishing to Artifactory is drawn once, in [System context](@/architecture/context.md).

**The plugin is a process of Sauron.** Every command that needs the sentences, `run`, `validate` and `vocabulary`, starts every declared plugin and reads its sentences and the schema of its settings. `validate` and `run` then check each plugin's settings against its schema, with values from `SAURON_PLUGIN_*` variables laid over them; `vocabulary` checks none. Only `run` sends a plugin its settings. The plugin's spans travel back to the CLI, which writes them with its own, and its log lines on stderr are logged by the CLI's logger.

**The container runtime runs beside the CLI.** It is Docker or Podman, driven through the docker or podman CLI on the CLI's host, which reaches the engine that DOCKER_HOST, DOCKER_CONTEXT, CONTAINER_HOST or CONTAINER_CONNECTION names, the local one by default. A container gets none of the host's environment, its image is pulled each time, and every container a scenario started is removed when the scenario ends.

**The vocabulary page is its own container.** `sauron vocabulary --format html` writes it to a file, or, with no file, serves it on `--addr`, loopback on a free port by default, and answers only `GET /`. The page loads nothing from anywhere else: the document is inside it, and the page generates its JSON and YAML downloads itself.

**The report directory is the run's machine output.** What `run` prints is for people; a script reads `overview.yaml`. The files are rewritten as the run goes, so a run that stops leaves what it reached. Nothing that may be secret is written: no parameter, the configuration without tokens, passwords or plugin settings, and the configuration's credentials and every plugin setting declared sensitive masked as `***`.

**Only `run` reaches the outside systems.** `validate` and `vocabulary` call no Git repository or engine and need no credentials.

{% <deep title="Where the notes come from"> %}
The CLI README: [Commands and flags](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#commands-and-flags), [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration), [Report directory](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#report-directory), [The vocabulary](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-vocabulary), [Telemetry](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#telemetry) and [Plugins](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#plugins-internalintegrationplugin); the SDK README's [Protocol](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#protocol).
{% </deep> %}

## Zoom

- [Components](@/architecture/components.md) zooms on the CLI and a plugin: how a plugin lets Sauron check what a CI workflow did to an external system.
- Behaviour over time: [a run](@/architecture/runtime/a-run.md), [a step](@/architecture/runtime/a-step.md), [a plugin call](@/architecture/runtime/a-plugin-call.md), [drain and cancel](@/architecture/runtime/drain-and-cancel.md).
- For contributors, the code of each container: the [code map](@/quality/code-map/cli-run-pipeline.md) under Quality.
