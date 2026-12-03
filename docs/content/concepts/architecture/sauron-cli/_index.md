+++
title = "Sauron CLI"
description = "The sauron binary in depth: what it relates to, where its commands, configuration, outputs and mask are described, and the workflows it carries."
weight = 30
sort_by = "weight"
template = "docs.html"

[extra]
kind = "view"
audience = ["operator", "developer", "security"]
view = "c2"
diagram = "c2-sauron-cli"
+++

The Sauron CLI is the `sauron` binary, and every other container of Sauron exists because it starts, writes or drives it. This page shows what the CLI relates to, points to the pages that hold its commands, configuration, outputs, secret mask, logs and traces, then links the four workflows it carries, whose pages show the components inside it. [Containers](@/concepts/architecture/containers.md) shows it among the other containers.

{{ <diagram src="c2-sauron-cli" alt="The operator runs the commands of the Sauron CLI and sends it signals. Inside the Sauron boundary, the CLI starts, configures and calls the Sauron plugin, which sends its spans and log lines back; it serves the web app on loopback, which the operator uses in a browser, writes the report directory as the run goes, and runs containers with the container runtime through the docker or podman CLI. Outside, the CLI changes the project on the Git Repository Server, starts and follows workflows on the CI Workflow Engine, and downloads and reads from Artifactory, from which the container runtime pulls images. The CI Workflow Engine runs the workflows of the Git Repository Server's projects." /> }}

The operator runs `sauron`, `sauron run`, `validate`, `mcp`, `show vocabulary`, `export vocabulary` or `version` from a shell and may stop a run with SIGINT or SIGTERM. The CLI starts each declared plugin as a child process, reads its sentences, configures it in `run` and calls it for a step; the plugin sends its spans and log lines back. `sauron` with no command serves the web app on the loopback interface, and the operator uses it in a browser; the same listener serves Sauron's tools at `/mcp`, and `sauron mcp` serves them on its standard input and output, as [AI agents](@/concepts/ai-agents.md) says. The vocabulary commands print or write the vocabulary document. `run` writes the report directory as it goes and runs the containers a scenario names through the docker or podman CLI. Over HTTP, `run` changes branches, commits and merge requests on the Git Repository Server, starts and follows workflows, jobs, logs and artifacts on the CI Workflow Engine, and downloads files and packages and reads image manifests from Artifactory, from whose container registry the container runtime pulls the images it runs. The CI Workflow Engine runs the workflows of the Git Repository Server's projects; what a workflow does once started is the CI's doing: Sauron only follows it and checks what it left.

| Element | Type | Role | Details |
|---|---|---|---|
| {{ <ref id="ctx.operator" /> }} | Person | Runs the commands and reads what they print | Sends SIGINT or SIGTERM to drain or cancel a run |
| {{ <ref id="ctr.cli" /> }} | Container | The binary this page describes | Go. The web server, `mcp`, `run`, `validate` and the vocabulary commands each load one configuration and build one secret mask and one application graph |
| {{ <ref id="ctr.plugin" /> }} | Container | Adds sentences that `run`, `validate`, the vocabulary commands and the web app read | Go, plugin-sdk, gRPC. See [Sauron plugin](@/concepts/architecture/sauron-plugin/_index.md) |
| {{ <ref id="ctr.webapp" /> }} | Container | What `sauron` serves with no command, for an operator to use in a browser | TypeScript, HTML, CSS. Served on loopback |
| {{ <ref id="ctr.report" /> }} | Container (folder) | What `run` writes and a script reads | YAML, text, JSON Lines. Rewritten on every event |
| {{ <ref id="ctr.containerruntime" /> }} | Container | Runs the containers a scenario names | Docker or Podman, through its CLI |
| {{ <ref id="ctx.gitserver" /> }} | External system | Holds the project a scenario changes | GitHub or GitLab, over HTTP; exactly one repository per configuration |
| {{ <ref id="ctx.ciengine" /> }} | External system | Runs the workflows a scenario starts and asserts on | The Git server's own CI, or Argo Workflows; one engine per command |
| {{ <ref id="ctx.artifactory" /> }} | External system | Holds what the CI produced | Maven, npm and container registries and file servers, over HTTP |

## What it does

- **Commands.** The commands, their flags, what each reaches and the credentials each needs are in [Commands](@/reference/commands.md#commands-and-flags). A command's scenarios run on one engine, chosen as [Configuration](@/reference/configuration.md#engines) says.
- **Configuration.** Every command but `version` loads one strict configuration once, before anything starts; its sources, keys, defaults and errors are in [Configuration](@/reference/configuration.md#configuration).
- **Outputs.** A command prints its result for people, writes its errors and logs on the error output, and `run` writes the report for scripts; the statuses are in [Exit status](@/reference/commands.md#exit-status) and the files in [Report directory](@/reference/report-directory.md#report-directory).
- **The secret mask.** Every command that loads the configuration builds one mask, which each output applies: see [What is masked](@/reference/telemetry.md#what-is-masked).
- **Logs and traces.** The logs and the one trace per scenario are in [Telemetry](@/reference/telemetry.md).

## Workflows

- [Running a project](@/concepts/architecture/sauron-cli/running-a-project.md): one `sauron run`, from the command to its verdict, through the entry point, the commands, the configuration, the application core, telemetry, the use cases and the execution service.
- [Executing a step](@/concepts/architecture/sauron-cli/executing-a-step.md): one step of a scenario, through the sentences, the catalog, the runtime, the scenario initializer and the built-in providers and toolkit.
- [Hosting plugins](@/concepts/architecture/sauron-cli/hosting-plugins.md): how the CLI launches, checks, configures and calls the plugins.
- [Drain and cancel](@/concepts/architecture/sauron-cli/drain-and-cancel.md): what SIGINT and SIGTERM do to a run.

The decisions that shape how the CLI works inside are on [the Sauron CLI decisions](@/specification/decisions/sauron-cli.md), and each workflow page ends with the ones it follows.
