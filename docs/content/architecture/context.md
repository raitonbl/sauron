+++
title = "System context"
description = "Sauron seen from outside: the people who use it and the systems it drives, downloads from and exports traces to."
weight = 1

[extra]
kind = "view"
audience = ["product-manager", "product-owner", "operator", "developer", "plugin-author", "security"]
level = "overview"
view = "c1"
diagram = "c1-context"

[[extra.elements]]
id = "ctx.scenarioauthor"
name = "Scenario author"
type = "Person"
technology = "Gherkin"
does = "Writes the feature files: the scenarios sauron runs, in its closed vocabulary."
source = "cli/README.md#the-vocabulary"

[[extra.elements]]
id = "ctx.operator"
name = "Operator"
type = "Person"
technology = ""
does = "Writes the configuration file, runs the sauron commands and reads what a run reports."
source = "cli/README.md#configuration"

[[extra.elements]]
id = "ctx.pluginauthor"
name = "Plugin author"
type = "Person"
technology = "Go, plugin-sdk"
does = "Builds a plugin binary with plugin-sdk to add sentences to the vocabulary."
source = "plugin-sdk/README.md#packages"

[[extra.elements]]
id = "ctx.sauron"
name = "sauron"
type = "Software system"
technology = "Go"
does = "Tests CI/CD workflows (GitHub, GitLab, Argo Workflows) with scenarios written in a closed Gherkin vocabulary."
source = "README.md#sauron"

[[extra.elements]]
id = "ctx.github"
name = "GitHub"
type = "External system"
technology = "kind github, HTTP"
does = "Git host: holds the project a scenario changes, its branches, staged files, commits and merge requests. The public service or GitHub Enterprise."
source = "cli/README.md#configuration"

[[extra.elements]]
id = "ctx.gitlab"
name = "GitLab"
type = "External system"
technology = "kind gitlab, HTTP"
does = "Git host: holds the project a scenario changes, its branches, staged files, commits and merge requests."
source = "cli/README.md#configuration"

[[extra.elements]]
id = "ctx.gitlabci"
name = "GitLab CI"
type = "External system"
technology = "the repository's own CI, HTTP"
does = "CI engine: reacts to Git events and runs the workflows a scenario asserts on: jobs, logs, artifacts and status."
source = "cli/README.md#configuration"

[[extra.elements]]
id = "ctx.githubactions"
name = "GitHub Actions"
type = "External system"
technology = "the repository's own CI, HTTP"
does = "CI engine: reacts to Git events and runs the workflows a scenario asserts on: jobs, logs, artifacts and status."
source = "cli/README.md#configuration"

[[extra.elements]]
id = "ctx.argo"
name = "Argo Workflows"
type = "External system"
technology = "kind argo-workflows, REST API"
does = "Engine that is not the repository's own: runs the workflows a scenario starts and asserts on. Sauron reaches the Argo Server through its REST API."
source = "cli/README.md#configuration"

[[extra.elements]]
id = "ctx.artifacts"
name = "File servers and registries"
type = "External system"
technology = "HTTP, Maven, npm, container registries"
does = "Serve the files and packages that a scenario downloads or checks, and the image manifests and configs it reads."
source = "cli/README.md#configuration"

[[extra.elements]]
id = "ctx.container"
name = "Container runtime (Docker or Podman)"
type = "External system"
technology = "docker or podman CLI"
does = "Runs and starts the containers a scenario names. sauron calls the CLI that registries.container.provider names, docker by default or podman, and removes every container it started when the scenario ends."
source = "cli/README.md#configuration"

[[extra.elements]]
id = "ctx.plugin"
name = "Plugin"
type = "External system"
technology = "gRPC, go-plugin"
does = "An out-of-process extension that sauron starts and calls to run the sentences it adds."
source = "cli/README.md#plugins-internalintegrationplugin"

[[extra.elements]]
id = "ctx.collector"
name = "OpenTelemetry collector"
type = "External system"
technology = "OTLP"
does = "Optional: receives the traces sauron exports when OTEL_TRACES_EXPORTER is otlp."
source = "cli/README.md#telemetry"
+++

{{ <diagram src="c1-context" alt="sauron at the centre. A scenario author writes feature files for it, an operator writes its configuration file, runs its commands and reads its report, and a plugin author builds plugins. sauron changes the Git hosts GitHub and GitLab, starts workflows and triggers jobs on the engines GitHub Actions, GitLab CI and Argo Workflows and follows them, downloads files and packages from file servers and registries and reads image manifests and configs from registries, runs containers through a container runtime, Docker or Podman, starts and calls plugins, and exports traces to an OpenTelemetry collector, which is optional." /> }}

{% <takeaways> %}
- Three people meet `sauron`: the scenario author writes feature files, the operator runs the commands and reads the report, the plugin author builds plugins.
- A scenario changes a Git host, GitHub or GitLab, and asserts on an engine: that host's own CI or Argo Workflows.
- A plugin is a separate process that `sauron` starts, and the collector is used only when it is configured.
{% </takeaways> %}

## Legend

The diagram's legend gives the four shapes: a person, the system this site documents, an external system, and an external system that is optional, used only when configured. An arrow reads from its tail to its head, with the technology in brackets. The table at the end of the page defines each element once.

## Relationships

| From | To | What | How |
|---|---|---|---|
| {{ <ref id="ctx.scenarioauthor" /> }} | {{ <ref id="ctx.sauron" /> }} | Writes feature files for | Gherkin |
| {{ <ref id="ctx.operator" /> }} | {{ <ref id="ctx.sauron" /> }} | Writes the configuration file of; runs, validates and shows the vocabulary with; reads the report of | CLI |
| {{ <ref id="ctx.pluginauthor" /> }} | {{ <ref id="ctx.plugin" /> }} | Builds with `plugin-sdk` | |
| {{ <ref id="ctx.sauron" /> }} | {{ <ref id="ctx.github" /> }}, {{ <ref id="ctx.gitlab" /> }} | Changes branches, commits and merge requests | HTTP |
| {{ <ref id="ctx.sauron" /> }} | {{ <ref id="ctx.githubactions" /> }}, {{ <ref id="ctx.gitlabci" /> }}, {{ <ref id="ctx.argo" /> }} | Starts workflows, triggers jobs that wait for a person; follows workflows, jobs, logs and artifacts | HTTP |
| {{ <ref id="ctx.sauron" /> }} | {{ <ref id="ctx.artifacts" /> }} | Downloads files and packages and reads image manifests and configs from | HTTP |
| {{ <ref id="ctx.sauron" /> }} | {{ <ref id="ctx.container" /> }} | Runs and starts containers with, and removes them | docker or podman CLI |
| {{ <ref id="ctx.sauron" /> }} | {{ <ref id="ctx.plugin" /> }} | Starts and calls | gRPC |
| {{ <ref id="ctx.sauron" /> }} | {{ <ref id="ctx.collector" /> }} | Exports traces to | OTLP |

## Notes

**One Git host and one engine at a time.** The configuration names exactly one repository, of kind `gitlab` or `github`, and the scenarios of a command run on one engine. The diagram shows every host and engine `sauron` can work with, not what one run reaches.

**Two kinds of engine.** GitHub Actions and GitLab CI are the repository's own CI: an engine of the configuration that refers to the repository. Argo Workflows is an engine of its own kind, with its own address, and `sauron` reaches the Argo Server through its REST API. Three sentences, the Git-only ones, need the repository's own CI as the engine.

**Downloads.** The file servers and the Maven, npm and container registries are each configured separately. Of an image, only the manifest and the config are read.

**Plugins.** Every plugin is declared in the configuration. `sauron` starts each one as a process, with none of its own environment, and calls it over gRPC.

**Traces.** Only `run` records traces. It writes every span to the report, and also exports it to the collector when `OTEL_TRACES_EXPORTER` is `otlp`.

**Containers.** A scenario's containers run through the CLI of a container runtime, `docker` or `podman`, which `registries.container.provider` names. A container gets none of the host's environment, and every container a scenario started is removed when the scenario ends. Local programs, the files and jars a scenario runs, are not in this view: they run on the host `sauron` runs on.

**Not in this view.** The report directory is a folder that `run` writes, not a system. The same holds for the host files that credentials are read from.

{% <deep title="Where the notes come from"> %}
Each note retells the CLI README: [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration) for the repository, the engines, the servers, the registries and the plugins, [The language](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-language) for the Git-only sentences, the images and the containers, [Telemetry](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#telemetry) for the traces, and [Integration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#integration-internalintegration) and [Plugins](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#plugins-internalintegrationplugin) for the Argo client and the plugin process.
{% </deep> %}

## Zoom

[Containers](@/architecture/containers.md) opens `sauron`: the CLI, the plugin processes it starts, the vocabulary page and the report directory.
