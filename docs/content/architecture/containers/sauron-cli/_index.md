+++
title = "Sauron CLI"
description = "The sauron binary in depth: its four commands, the configuration it loads, what it prints and writes, the one secret mask, its logs and traces, and the workflows it carries."
weight = 2
sort_by = "weight"
template = "docs.html"

[extra]
kind = "view"
audience = ["operator", "developer", "security"]
level = "detail"
view = "c2"
diagram = "c2-sauron-cli"
+++

The Sauron CLI is the `sauron` binary, and every other container of Sauron exists because it starts, writes or drives it. This page shows what the CLI relates to, then goes through its commands, its configuration, its outputs, the secret mask, its logs and traces, then links the four workflows it carries, whose pages show the components inside it. The [Overview](@/architecture/containers/overview.md) shows it among the other containers.

{{ <diagram src="c2-sauron-cli" alt="The operator runs the commands of the Sauron CLI and sends it signals. Inside the Sauron boundary, the CLI starts, configures and calls the Sauron plugin, which sends its spans and log lines back; it writes or serves the vocabulary page, writes the report directory as the run goes, and runs containers with the container runtime through the docker or podman CLI. Outside, the CLI changes the project on the Git Repository Server, starts and follows workflows on the CI Workflow Engine, and downloads and reads from Artifactory, from which the container runtime pulls images. The CI Workflow Engine runs the workflows of the Git Repository Server's projects." /> }}

The operator runs `sauron run`, `validate`, `vocabulary` or `version` from a shell and may stop a run with SIGINT or SIGTERM. The CLI starts each declared plugin as a child process, reads its sentences, configures it in `run` and calls it for a step; the plugin sends its spans and log lines back. `vocabulary` writes the vocabulary page to a file or serves it. `run` writes the report directory as it goes and runs the containers a scenario names through the docker or podman CLI. Over HTTP, `run` changes branches, commits and merge requests on the Git Repository Server, starts and follows workflows, jobs, logs and artifacts on the CI Workflow Engine, and downloads files and packages and reads image manifests from Artifactory, from whose container registry the container runtime pulls the images it runs. The CI Workflow Engine runs the workflows of the Git Repository Server's projects; what a workflow does once started is the CI's doing: Sauron only follows it and checks what it left.

| Element | Type | Role | Details |
|---|---|---|---|
| {{ <ref id="ctx.operator" /> }} | Person | Runs the commands and reads what they print | Sends SIGINT or SIGTERM to drain or cancel a run |
| {{ <ref id="ctr.cli" /> }} | Container | The binary this page describes | Go. `run`, `validate` and `vocabulary` each load one configuration and build one secret mask and one application graph |
| {{ <ref id="ctr.plugin" /> }} | Container | Adds sentences that `run`, `validate` and `vocabulary` read | Go, plugin-sdk, gRPC. See [Sauron plugin](@/architecture/containers/sauron-plugin/_index.md) |
| {{ <ref id="ctr.vocabulary" /> }} | Container | What `vocabulary --format html` produces | HTML, CSS, JavaScript. Written to a file, or served on `--addr` |
| {{ <ref id="ctr.report" /> }} | Container (folder) | What `run` writes and a script reads | YAML, text, JSON Lines. Rewritten on every event |
| {{ <ref id="ctr.containerruntime" /> }} | Container | Runs the containers a scenario names | Docker or Podman, through its CLI |
| {{ <ref id="ctx.gitserver" /> }} | External system | Holds the project a scenario changes | GitHub or GitLab, over HTTP; exactly one repository per configuration |
| {{ <ref id="ctx.ciengine" /> }} | External system | Runs the workflows a scenario starts and asserts on | The Git server's own CI, or Argo Workflows; one engine per command |
| {{ <ref id="ctx.artifactory" /> }} | External system | Holds what the CI produced | Maven, npm and container registries and file servers, over HTTP |

## Commands

| Command | Does | Credentials | Reaches |
|---|---|---|---|
| `sauron run <path> <report-dir>` | Runs the scenarios of a feature file or a book and writes their report | the repository's token and the `http.servers` secrets | the Git Repository Server, the engine, Artifactory, the container runtime, the plugins (launched, checked, configured) |
| `sauron validate <path>` | Checks every feature file before anything runs: `ok` or `invalid` per file | none | the plugins only (launched, settings checked, never configured) |
| `sauron vocabulary [file]` (alias `vocab`) | Shows the sentences, types and dynamic values the configuration allows | none | the plugins only (launched; sentences read) |
| `sauron version` | Prints the name, the version and the commit | none | nothing; loads no configuration |

`validate` reports a file that does not parse, each Git-only step when the engine is not the repository's own CI, each step `the workflow is started on the merge request` when it is GitHub's own CI, and each literal value its placeholder's type refuses; a step no sentence matches is not reported. `vocabulary` needs an engine, from `--engine` or the configuration's `default: true`. Only `run` takes `--repository-url`, `--repository-token`, `--parameter` and `--progress`; only `vocabulary` takes `--format` and `--addr`. The flags of each command are in [Commands and flags](@/use/commands.md#commands-and-flags).

## Configuration

The operator writes one file. It opens with `apiVersion: sauron.delfimarime.github.io/v1alpha1` and `kind: Configuration`, and every setting goes under `spec`.

- **Sources.** `--config` names the file and the repeatable `--set key=value` overrides one key, written without `spec.`. A `SAURON_` environment variable (`SAURON_EXECUTION_SCENARIO_TIMEOUT`) overrides a key the file or the defaults already have; it cannot declare a custom type or a plugin. The `--repository-*` flags win over `--set`. A run's parameters come only from `--parameter name=value` or `SAURON_PARAMETER_<NAME>`, never from the file.
- **Once, first.** `run`, `validate` and `vocabulary` load the configuration once, before anything starts. A bad file, override or value is one error line on the error output.
- **Strict.** An unknown key is an error naming its path, and a value in the file must have the type its key declares: nothing is converted. Environment variables and `--set` are text, parsed to the key's type.
- **What a command needs.** Loading checks the structure. `run` then requires the credentials: without the repository's token it fails, naming `repository.token`, `--repository-token` and `SAURON_REPOSITORY_TOKEN`. `validate` and `vocabulary` require none.
- **The engine.** A command's scenarios run on one engine: the one `--engine` names, else the one marked `default: true`, else the repository's own CI.

Every key, default and error is in [Configuration](@/use/configuration.md#configuration).

## Outputs

- **The output** is the command's result, for people, and never has colour. `run` prints, when it ends, the table of every scenario that finished (`NAME`, `FEATURE`, `GROUP`, `STATUS`, `STEP`, `AGE`), then `Failures:` with each failed scenario, where it stopped and its error, then the totals and `Report: <report-dir>`. `validate` prints a line per feature file; `vocabulary` writes its document or the address it serves the page on.
- **The error output** carries the log lines, the error a command fails with (`Error: …`) and, in `run`, the progress table. `--progress auto` redraws the table in place when the error output is a terminal, `CI` is not set and `TERM` is not `dumb`; otherwise it appends a row each time a scenario's status changes. `live`, `append` and `none` choose one.
- **The report** is what a script reads: the run's `overview.yaml`, with its status and verdict, and a folder per scenario. See [Report directory](@/architecture/containers/overview.md#report-directory).
- **The exit code** of `run` is non-zero when a feature file did not pass; that of `validate`, when a file is invalid. Any command that fails exits non-zero.

## The secret mask

`run`, `validate` and `vocabulary` each build one secret mask from the configuration's credentials: the repository's token, the proxy's password, each engine's token, and each `http.servers` password, token and header value. In `run` and `validate`, the value of every sensitive plugin setting is added when the plugins start, before any plugin is configured and before any diagnostic is printed. From then on every output carries each secret as `***`: the log lines, the spans, the report's files, the error a command prints and each line of `validate`.

A plugin's other settings are not masked. A number a plugin sends in a log line or a span attribute is masked when its shortest decimal form holds a secret, so a sensitive number given in another form (`001234567`) is not. The report never holds a parameter, not even its name, nor a token, a password or a plugin setting, and a span's `url.full` loses its query.

## Logs and traces

**Logs.** `run`, `validate` and `vocabulary` log ECS JSON on the error output, and `version` logs nothing, each line tagged with `service.name` and `service.version`, at `log.level` (`info` by default; `debug` adds a line per HTTP request). `run` also writes the same lines, masked, to the report: a line carrying a scenario's `trace.id` to that scenario's `logs.jsonl`, any other to the run's. The run's file opens when the run starts, so a line logged before, while the application and the plugins start, is only on the error output. A plugin's log lines join Sauron's the same way.

**Traces.** Only `run` records traces, every span, and writes them as OTLP JSON Lines to the report's `traces.jsonl` files. With `OTEL_TRACES_EXPORTER=console` it also prints them on the error output; any other value is ignored, and no span leaves the host. The run has one root span (`sauron run`) holding `discover` and a `parse` per file. Each scenario has a trace of its own, linked to the root span: a `scenario <name>` span, ending after its cleanup, with a `step <text>` span per step that runs; the HTTP requests and the calls to a plugin that a step or the cleanup makes nest under them, in the scenario's trace. A plugin continues that trace and sends its spans back, so they land in the scenario's file. The plugins start before the root span: each call of their start, for their sentences and settings schema and `Configure`, is a trace of its own, written to the run's file when the run starts.

## Workflows

- [Running a book](@/architecture/containers/sauron-cli/running-a-collection.md): one `sauron run`, from the command to its verdict, through the entry point, the commands, the configuration, the application core, telemetry, the use cases and the execution service.
- [Executing a step](@/architecture/containers/sauron-cli/executing-a-step.md): one step of a scenario, through the sentences, the catalog, the runtime, the scenario initializer and the built-in providers and toolkit.
- [Hosting plugins](@/architecture/containers/sauron-cli/hosting-plugins.md): how the CLI launches, checks, configures and calls the plugins.
- [Drain and cancel](@/architecture/containers/sauron-cli/drain-and-cancel.md): what SIGINT and SIGTERM do to a run.

The decisions that shape how the CLI works inside are on [Design decisions](@/architecture/containers/sauron-cli/design-decisions.md), and each workflow page ends with the ones it follows.
