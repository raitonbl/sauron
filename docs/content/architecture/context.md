+++
title = "System context"
description = "Sauron seen from outside, by role: the people who use it, the Git Repository Server and CI Workflow Engine it tests, the Artifactory it reads, and what a plugin checks."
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
does = "Writes the feature files: the scenarios Sauron runs, in its closed vocabulary."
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
name = "Sauron"
type = "Software system"
technology = "Go"
does = "Performs tests on the CI workflows of projects hosted on the Git Repository Server, through the CI Workflow Engine, to validate that the CI behaves properly."
source = "README.md#sauron"

[[extra.elements]]
id = "ctx.gitserver"
name = "Git Repository Server"
type = "External system"
technology = "GitHub, GitLab"
does = "Holds the source code of the projects under CI; also provides CI capabilities, being a CI Workflow Engine itself."
source = "cli/README.md#configuration"

[[extra.elements]]
id = "ctx.ciengine"
name = "CI Workflow Engine"
type = "External system"
technology = "Argo Workflows; GitHub Actions and GitLab CI as the Git server's own"
does = "Executes CI workflows for projects hosted on the Git Repository Server."
source = "cli/README.md#configuration"

[[extra.elements]]
id = "ctx.artifactory"
name = "Artifactory"
type = "External system"
technology = "npm, Maven, container images, files"
does = "Holds the packages CI produces: npm and Maven packages, container images and files."
source = "cli/README.md#configuration"

[[extra.elements]]
id = "ctx.external"
name = "External system"
type = "External system"
technology = ""
does = "Any system a plugin lets Sauron check: a CI workflow acts on it, and a plugin's sentences check what it did."
source = "plugin-sdk/README.md#packages"
+++

{{ <diagram src="c1-context" alt="Sauron at the centre. A scenario author writes feature files for it, an operator writes its configuration file, runs its commands and reads its report, and a plugin author builds plugins for it. Sauron changes branches, commits and merge requests on the Git Repository Server, starts and follows workflows on the CI Workflow Engine, downloads files and packages from Artifactory and reads image manifests and configs there, and checks an external system through a plugin's sentences. The CI Workflow Engine executes CI workflows for the projects hosted on the Git Repository Server, publishes the packages its workflows build to Artifactory, and its workflows act on the external system." /> }}

{% <takeaways> %}
- Three people meet Sauron: the scenario author writes feature files, the operator runs the commands and reads the report, the plugin author builds plugins.
- Sauron changes a project on the Git Repository Server, starts and follows its CI on the CI Workflow Engine, then checks what that CI left behind: packages in Artifactory, or, through a plugin, any external system.
- The systems are drawn by role; GitHub, GitLab, Argo Workflows and the registries are the products behind each role.
{% </takeaways> %}

## Legend

The diagram's legend gives the three shapes: a person, the system this site documents, and an external system. A technology label in brackets names the products that play a role. An arrow reads from its tail to its head, with the technology in brackets. The table at the end of the page defines each element once.

## Relationships

| From | To | What | How |
|---|---|---|---|
| {{ <ref id="ctx.scenarioauthor" /> }} | {{ <ref id="ctx.sauron" /> }} | Writes feature files for | Gherkin |
| {{ <ref id="ctx.operator" /> }} | {{ <ref id="ctx.sauron" /> }} | Writes the configuration file of; runs, validates and shows the vocabulary with; reads the report of | CLI |
| {{ <ref id="ctx.pluginauthor" /> }} | {{ <ref id="ctx.sauron" /> }} | Builds plugins for | Go, `plugin-sdk` |
| {{ <ref id="ctx.sauron" /> }} | {{ <ref id="ctx.gitserver" /> }} | Changes branches, commits and merge requests | HTTP |
| {{ <ref id="ctx.sauron" /> }} | {{ <ref id="ctx.ciengine" /> }} | Starts workflows, triggers jobs that wait for a person; follows workflows, jobs, logs and artifacts | HTTP |
| {{ <ref id="ctx.sauron" /> }} | {{ <ref id="ctx.artifactory" /> }} | Downloads files and packages and reads image manifests and configs from | HTTP |
| {{ <ref id="ctx.sauron" /> }} | {{ <ref id="ctx.external" /> }} | Checks, through a plugin's sentences | |
| {{ <ref id="ctx.ciengine" /> }} | {{ <ref id="ctx.gitserver" /> }} | Executes CI workflows for the projects hosted on | the CI's doing |
| {{ <ref id="ctx.ciengine" /> }} | {{ <ref id="ctx.artifactory" /> }} | Publishes the packages its workflows build to | the CI's doing |
| {{ <ref id="ctx.ciengine" /> }} | {{ <ref id="ctx.external" /> }} | Its workflows act on | the CI's doing |

## Notes

**The CI's doing.** The last three relationships are what the CI does, not Sauron: Sauron only observes them, through the workflow it follows and through what it checks afterwards.

**One Git Repository Server and one engine at a time.** The configuration names exactly one repository, of kind `gitlab` or `github`, and the scenarios of a command run on one engine. The engine is either the Git Repository Server's own CI, GitHub Actions or GitLab CI, or Argo Workflows, an engine of its own kind with its own address. Three sentences, the Git-only ones, need the server's own CI as the engine.

**Artifactory is a role.** The file servers and the Maven, npm and container registries a scenario reads are each configured separately; together they hold what the CI produces. Of an image, only the manifest and the config are read.

**Plugins are part of Sauron.** A plugin author builds a plugin, and the plugin runs as a process of Sauron (see [Containers](@/architecture/containers.md)). What it lets Sauron check is the external system.

**Traces.** Only `run` records traces, and it writes every span to its report. No trace leaves Sauron: with `OTEL_TRACES_EXPORTER` set to `console` the spans are also printed on the error output, and any other value is ignored.

**Not in this view.** The container runtime, Docker or Podman, runs the containers a scenario names, driven by the CLI through the docker or podman CLI on Sauron's host, so it is a container of Sauron in [Containers](@/architecture/containers.md). The report directory is a folder that `run` writes, and the host files that credentials are read from are files, not systems. Local programs, the files and jars a scenario runs, run on the same host.

{% <deep title="Where the notes come from"> %}
Each note retells the CLI README: [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration) for the repository, the engines, the servers, the registries and the plugins, [The language](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-language) for the Git-only sentences, the images and the containers, [Telemetry](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#telemetry) for the traces, and [Plugins](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#plugins-internalintegrationplugin) for the plugin process.
{% </deep> %}

## Zoom

[Containers](@/architecture/containers.md) opens Sauron, the Git Repository Server and Artifactory: the CLI, the plugin processes it starts, the vocabulary page, the report directory and the container runtime, and the parts of each foreign system the CLI touches.
