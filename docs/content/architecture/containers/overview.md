+++
title = "Overview"
description = "Inside Sauron: the CLI, the plugin processes, the vocabulary page, the report directory and the container runtime; around it, the systems the CLI reaches and the roles each provides."
weight = 1
aliases = ["architecture/containers/vocabulary-page/", "architecture/containers/report-directory/", "architecture/containers/container-runtime/"]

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
role = "The sauron binary. It loads the configuration, runs, validates and lists the sentences of scenarios, drives the Git repository, the engine and the built-in tools, starts the plugins, and writes the report of a run."
details = "Go. Four commands: `run`, `validate`, `vocabulary` and `version`. Only `run` reaches the systems around Sauron and needs credentials; `validate` and `vocabulary` call no Git repository or engine."
page = "architecture/containers/sauron-cli/_index.md"

[[extra.elements]]
id = "ctr.plugin"
name = "Sauron plugin"
type = "Container"
role = "A plugin process: a binary built with plugin-sdk, which serves the sentences it declares."
details = "Go, plugin-sdk, gRPC. The CLI starts it as a child process with none of its own environment. `run`, `validate` and `vocabulary` start every declared plugin and read its sentences and the schema of its settings; `run` and `validate` check its settings against that schema, and only `run` configures it and calls its operations. Its spans travel back to the CLI, which writes them with its own, and its log lines on stderr are logged by the CLI's logger."
page = "architecture/containers/sauron-plugin/_index.md"

[[extra.elements]]
id = "ctr.vocabulary"
name = "Vocabulary page"
type = "Container"
role = "One self-contained HTML file with its CSS, its script and the vocabulary document inside, which draws the sentences, types and dynamic values in the browser."
details = "HTML, CSS, JavaScript, in a browser. `sauron vocabulary --format html` writes it to a file or, with no file, serves it on `--addr`. It loads nothing from anywhere else."
page = "architecture/containers/overview.md#vocabulary-page"

[[extra.elements]]
id = "ctr.report"
name = "Report directory"
type = "Container (folder)"
role = "The folder a run writes as it goes: the run's machine output, which a script reads."
details = "YAML, text, OTLP JSON Lines, ECS JSON Lines. The run's `overview.yaml`, `traces.jsonl` and `logs.jsonl` and, per scenario, `overview.yaml`, `bdd.txt`, `traces.jsonl` and `logs.jsonl`. Nothing that may be secret is written."
page = "architecture/containers/overview.md#report-directory"

[[extra.elements]]
id = "ctr.containerruntime"
name = "Container runtime"
type = "Container"
role = "Runs the containers a scenario names."
details = "Docker or Podman. The CLI calls the CLI that `registries.container.provider` names, `docker` by default or `podman`, which reaches the engine the host's `DOCKER_HOST`, `DOCKER_CONTEXT`, `CONTAINER_HOST` or `CONTAINER_CONNECTION` names. Every container a scenario started is removed when the scenario ends."
page = "architecture/containers/overview.md#container-runtime"
+++

This view opens Sauron into its containers: the Sauron CLI, which does the work, and what it starts, writes or serves: the plugin processes, the vocabulary page, the report directory and the container runtime. Around it, the Git Repository Server and Artifactory are drawn whole, and the table below the diagram names the roles each provides; the CI Workflow Engine drawn on its own is the standalone engine, Argo Workflows, though its box keeps the label of System context, where the role also covers GitHub Actions and GitLab CI, the Git server's own engines. [System context](@/architecture/context.md) shows Sauron whole.

The Sauron CLI and the Sauron plugin each have a page of their own, linked from the table at the end of this page; the vocabulary page, the report directory and the container runtime are the last three sections of this page. The Sauron CLI carries four workflows, each with its components: [Running a book](@/architecture/containers/sauron-cli/running-a-collection.md), [Executing a step](@/architecture/containers/sauron-cli/executing-a-step.md), [Hosting plugins](@/architecture/containers/sauron-cli/hosting-plugins.md) and [Drain and cancel](@/architecture/containers/sauron-cli/drain-and-cancel.md); the Sauron plugin carries one, [Serving a plugin call](@/architecture/containers/sauron-plugin/serving-a-plugin-call.md).

{{ <diagram src="c2-containers" alt="Inside the Sauron boundary: the Sauron CLI, the Sauron plugin, the vocabulary page, the report directory and the container runtime. The operator runs the CLI and reads the vocabulary page and the report directory. The CLI starts and calls the plugin over gRPC, writes or serves the vocabulary page, writes the report directory and runs containers with the container runtime, which pulls images from Artifactory. Outside the boundary, over HTTP, the CLI changes the project on the Git Repository Server and starts and follows its CI, starts and follows workflows on the CI Workflow Engine, and downloads files and packages from Artifactory and reads images there. The CI Workflow Engine reads the project on the Git Repository Server." /> }}

The operator runs the CLI's commands and sends a run its signals, reads the vocabulary page in a browser, and reads the report directory's `overview.yaml` with a script; what `run` prints is for people.

The CLI starts each plugin, with none of the CLI's environment, reads its sentences and the schema of its settings, configures it and calls it over gRPC; the plugin sends back its spans, and its log lines on stderr. The CLI writes the vocabulary page to a file or serves it on `--addr`, writes the report directory as the run goes, and runs, starts, execs in and removes containers with the `docker` or `podman` CLI. The container runtime pulls the image of each container from the container registry.

Toward the foreign systems the CLI speaks HTTP. It changes branches, commits and merge requests in the Git repository. On the built-in CI Workflow Engine it starts workflows and triggers jobs that wait for a person, then follows workflows, jobs, logs and artifacts; it does the same on the standalone engine through the Argo Server's REST API. It reads image manifests and configs from the container registry, resolves and downloads packages from the npm and Maven registries, and downloads files from the file server.

Two relations are the CI's doing, which Sauron only observes; the first happens inside the Git Repository Server and is not drawn. The Git repository triggers workflows of the built-in engine on pushes and merge requests, and a Git-only sentence checks that the last Git event triggered a workflow, or none. The standalone engine's workflows read the project at the ref Sauron passes, in the template parameter that `refParameter` names.

| Element | Type | Role | Details |
|---|---|---|---|
| {{ <ref id="ctx.operator" /> }} | Person | Runs the CLI's commands and sends a run its signals; reads the vocabulary page and the report directory | A browser, for the page; a script, for `overview.yaml` |
| {{ <ref id="ctx.gitserver" /> }} | External system | Two roles. **The Git repository**: the project a scenario changes, its branches, staged files, commits and merge requests. **The built-in CI Workflow Engine**: the server's own engine, which reacts to Git events and runs the workflows a scenario asserts on, their jobs, logs, artifacts and status | GitHub, GitLab; HTTP API. The one repository of the configuration, of kind `gitlab` or `github`. Its engine is GitHub Actions or GitLab CI: an engine written `$ref: repository`, and the one that runs when no engine is selected. The Git-only sentences need that engine |
| {{ <ref id="ctx.ciengine" /> }} | External system | The standalone engine: runs the workflows a scenario starts and asserts on | Argo Workflows, through the Argo Server's REST API |
| {{ <ref id="ctx.artifactory" /> }} | External system | Four roles. **The container registry** hosts the images the CI workflows build. **The npm registry** and **the Maven registry** host the packages the CI workflows publish. **The file server** serves the files a scenario downloads | HTTP. Images: the CLI reads only an image's manifest and config, with no daemon and no layers; the container runtime pulls the image of each container a scenario runs; the credentials are the host's. npm: the `http.servers` entry `registries.npm.server` names, else the registry the host's npm, pnpm or Yarn configuration gives, else `registry.npmjs.org`. Maven: the `http.servers` entry `registries.maven.server` names, else Maven Central or the mirror of Central that the host's `settings.xml` sets. Files: an `http.servers` entry names a URL prefix and the credential its requests carry; a request that matches none carries no credential |

## Vocabulary page {#vocabulary-page}

The vocabulary page is what `sauron vocabulary` produces by default: one HTML file that shows every sentence a scenario can use with the configured repository, engine and plugins, every placeholder type and every dynamic value. This view shows who makes it and who reads it.

{{ <diagram src="c2-vocabulary-page" alt="The operator runs sauron vocabulary on the Sauron CLI. The CLI writes the vocabulary page to a file, or serves it on --addr, as HTML. The operator reads the page in a browser and downloads the vocabulary document from it." /> }}

The operator runs `sauron vocabulary` on the CLI, with `--format html`, the default. The CLI writes the page to the file it is given or, with no file, serves it on `--addr`. The operator reads the page in a browser, and downloads the vocabulary document from it as JSON or YAML, which the page generates itself.

| Element | Type | Role | Details |
|---|---|---|---|
| {{ <ref id="ctx.operator" /> }} | Person | Runs the command and reads the page | A browser, for the page |
| {{ <ref id="ctr.cli" /> }} | Container | Builds the vocabulary from the configuration and the plugins, then writes or serves the page | Go; needs no credentials and calls no Git repository or engine |
| {{ <ref id="ctr.vocabulary" /> }} | Container | Shows the sentences, the types and the dynamic values | HTML, CSS, JavaScript; one file that loads nothing from anywhere else |

What the page shows, how it is written or served and the command's flags are in [The vocabulary](@/use/commands.md#the-vocabulary); the document inside it is [The vocabulary document](@/use/language-reference.md#the-vocabulary-document).

## Report directory {#report-directory}

The report directory is the run's machine output: what `sauron run` prints is for people, and a script reads the report's `overview.yaml`. This view shows who writes it and who reads it.

{{ <diagram src="c2-report-directory" alt="The operator runs sauron run on the Sauron CLI. The CLI writes the report directory as the run goes. The operator reads overview.yaml in the report directory with a script." /> }}

The operator runs `sauron run <path> <report-dir>` on the CLI. The CLI writes the report to `<report-dir>`, its second argument, rewriting each file as the run goes. The operator, or a script, reads the run's `overview.yaml` there, and each scenario's files beside it.

| Element | Type | Role | Details |
|---|---|---|---|
| {{ <ref id="ctx.operator" /> }} | Person | Runs the command and reads the report | A script reads `overview.yaml` |
| {{ <ref id="ctr.cli" /> }} | Container | Writes the report of a run as it goes | Go; only `run` writes a report |
| {{ <ref id="ctr.report" /> }} | Container (folder) | Holds the run's overview and a folder per scenario | YAML, text, OTLP JSON Lines, ECS JSON Lines |

Its files and folders, when they are written, which folder a run accepts and what is never written are in [Report directory](@/use/report-and-telemetry.md#report-directory).

## Container runtime {#container-runtime}

The container runtime is Docker or Podman. The Sauron CLI drives it through the `docker` or `podman` CLI on its own host when a scenario runs or starts a container. This view shows the runtime between the CLI and the container registry.

{{ <diagram src="c2-container-runtime" alt="Inside the Sauron boundary, the Sauron CLI runs, starts, execs in and removes containers with the container runtime, through the docker or podman CLI. The container runtime pulls each image from Artifactory, its container registry. The CLI also reads image manifests and configs from Artifactory, over HTTP." /> }}

The CLI runs, starts, execs in and removes containers with the runtime's own CLI, and the runtime pulls the image of each container from the container registry. The image sentences are another path: the CLI reads an image's manifest and config from the container registry itself, over HTTP, with no daemon and no layers, so checking an image needs no runtime.

| Element | Type | Role | Details |
|---|---|---|---|
| {{ <ref id="ctr.cli" /> }} | Container | Runs the container sentences of a scenario, and removes the containers it started | Go; calls the runtime's CLI |
| {{ <ref id="ctr.containerruntime" /> }} | Container | Runs the containers a scenario names | Docker or Podman |
| {{ <ref id="ctx.artifactory" /> }} | External system | Its container registry hosts the images | HTTP; the credentials are the host's |

`registries.container.provider` names the CLI the containers run with: `docker`, the default, or `podman`, as [Configuration](@/use/configuration.md#configuration) says. Docker and Podman take the same arguments, so the provider is only the binary's name. What each container sentence does, which engine variables the provider's CLI gets, and what a container gets and leaves behind are in [The language](@/use/writing-scenarios.md#the-language).
