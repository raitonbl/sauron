+++
title = "Sauron CLI"
description = "The sauron binary in depth: its four commands, the configuration it loads, what it prints and writes, the one secret mask, its logs and traces, and how a run, a step and a signal go."
weight = 2

[extra]
kind = "view"
audience = ["operator", "developer", "security"]
level = "detail"
view = "c2"
diagram = "c2-sauron-cli"
+++

The Sauron CLI is the `sauron` binary, and every other container of Sauron exists because it starts, writes or drives it. This page shows what the CLI relates to, then goes through its commands, its configuration, its outputs, the secret mask, its logs and traces, and three sequences: a run, a step, and what a signal does to a run. The [Overview](@/architecture/containers/overview.md) shows it among the other containers; the components inside it are under [Components](#components).

{{ <diagram src="c2-sauron-cli" alt="The operator runs the commands of the Sauron CLI and sends it signals. Inside the Sauron boundary, the CLI starts, configures and calls the Sauron plugin, which sends its spans and log lines back; it writes or serves the vocabulary page, writes the report directory as the run goes, and runs containers with the container runtime through the docker or podman CLI. Outside, the CLI changes the project on the Git Repository Server, starts and follows workflows on the CI Workflow Engine, and downloads and reads from Artifactory, from which the container runtime pulls images. The CI Workflow Engine runs the workflows of the Git Repository Server's projects." /> }}

The operator runs `sauron run`, `validate`, `vocabulary` or `version` from a shell and may stop a run with SIGINT or SIGTERM. The CLI starts each declared plugin as a child process, reads its sentences, configures it in `run` and calls it for a step; the plugin sends its spans and log lines back. `vocabulary` writes the vocabulary page to a file or serves it. `run` writes the report directory as it goes and runs the containers a scenario names through the docker or podman CLI. Over HTTP, `run` changes branches, commits and merge requests on the Git Repository Server, starts and follows workflows, jobs, logs and artifacts on the CI Workflow Engine, and downloads files and packages and reads image manifests from Artifactory, from whose container registry the container runtime pulls the images it runs. The CI Workflow Engine runs the workflows of the Git Repository Server's projects; what a workflow does once started is the CI's doing: Sauron only follows it and checks what it left.

| Element | Type | Role | Details |
|---|---|---|---|
| {{ <ref id="ctx.operator" /> }} | Person | Runs the commands and reads what they print | Sends SIGINT or SIGTERM to drain or cancel a run |
| {{ <ref id="ctr.cli" /> }} | Container | The binary this page describes | Go. `run`, `validate` and `vocabulary` each load one configuration and build one secret mask and one application graph |
| {{ <ref id="ctr.plugin" /> }} | Container | Adds sentences that `run`, `validate` and `vocabulary` read | Go, plugin-sdk, go-plugin over gRPC. See [Sauron plugin](@/architecture/containers/sauron-plugin.md) |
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

`validate` reports a file that does not parse, each Git-only step when the engine is not the repository's own CI, and each literal value its placeholder's type refuses; a step no sentence matches is not reported. `vocabulary` needs an engine, from `--engine` or the configuration's `default: true`. Only `run` takes `--repository-url`, `--repository-token`, `--parameter` and `--progress`; only `vocabulary` takes `--format` and `--addr`. The flags of each command are in the CLI README's [Commands and flags](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#commands-and-flags).

## Configuration

The operator writes one file. It opens with `apiVersion: sauron.delfimarime.github.io/v1alpha1` and `kind: Configuration`, and every setting goes under `spec`.

- **Sources.** `--config` names the file and the repeatable `--set key=value` overrides one key, written without `spec.`. A `SAURON_` environment variable (`SAURON_EXECUTION_SCENARIO_TIMEOUT`) overrides a key the file or the defaults already have; it cannot declare a custom type or a plugin. The `--repository-*` flags win over `--set`. A run's parameters come only from `--parameter name=value` or `SAURON_PARAMETER_<NAME>`, never from the file.
- **Once, first.** `run`, `validate` and `vocabulary` load the configuration once, before anything starts. A bad file, override or value is one error line on the error output.
- **Strict.** An unknown key is an error naming its path, and a value in the file must have the type its key declares: nothing is converted. Environment variables and `--set` are text, parsed to the key's type.
- **What a command needs.** Loading checks the structure. `run` then requires the credentials: without the repository's token it fails, naming `repository.token`, `--repository-token` and `SAURON_REPOSITORY_TOKEN`. `validate` and `vocabulary` require none.
- **The engine.** A command's scenarios run on one engine: the one `--engine` names, else the one marked `default: true`, else the repository's own CI.

Every key, default and error is in the CLI README's [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration).

## Outputs

- **The output** is the command's result, for people, and never has colour. `run` prints, when it ends, the table of every scenario that finished (`NAME`, `FEATURE`, `GROUP`, `STATUS`, `STEP`, `AGE`), then `Failures:` with each failed scenario, where it stopped and its error, then the totals and `Report: <report-dir>`. `validate` prints a line per feature file; `vocabulary` writes its document or the address it serves the page on.
- **The error output** carries the log lines, the error a command fails with (`Error: …`) and, in `run`, the progress table. `--progress auto` redraws the table in place when the error output is a terminal, `CI` is not set and `TERM` is not `dumb`; otherwise it appends a row each time a scenario's status changes. `live`, `append` and `none` choose one.
- **The report** is what a script reads: the run's `overview.yaml`, with its status and verdict, and a folder per scenario. See [Report directory](@/architecture/containers/report-directory.md).
- **The exit code** of `run` is non-zero when a feature file did not pass; that of `validate`, when a file is invalid. Any command that fails exits non-zero.

## The secret mask

`run`, `validate` and `vocabulary` each build one secret mask from the configuration's credentials: the repository's token, the proxy's password, each engine's token, and each `http.servers` password, token and header value. In `run` and `validate`, the value of every sensitive plugin setting is added when the plugins start, before any plugin is configured and before any diagnostic is printed. From then on every output carries each secret as `***`: the log lines, the spans, the report's files, the error a command prints and each line of `validate`.

A plugin's other settings are not masked. A number a plugin sends in a log line or a span attribute is masked when its shortest decimal form holds a secret, so a sensitive number given in another form (`001234567`) is not. The report never holds a parameter, not even its name, nor a token, a password or a plugin setting, and a span's `url.full` loses its query.

## Logs and traces

**Logs.** `run`, `validate` and `vocabulary` log ECS JSON on the error output, and `version` logs nothing, each line tagged with `service.name` and `service.version`, at `log.level` (`info` by default; `debug` adds a line per HTTP request and the application's own events). `run` also writes the same lines, masked, to the report: a line carrying a scenario's `trace.id` to that scenario's `logs.jsonl`, any other to the run's. The run's file opens when the run starts, so a line logged before, while the application and the plugins start, is only on the error output. A plugin's log lines join Sauron's the same way.

**Traces.** Only `run` records traces, every span, and writes them as OTLP JSON Lines to the report's `traces.jsonl` files. With `OTEL_TRACES_EXPORTER=console` it also prints them on the error output; any other value is ignored, and no span leaves the host. The run has one root span (`sauron run`) holding `discover` and a `parse` per file. Each scenario has a trace of its own, linked to the root span: a `scenario <name>` span, ending after its cleanup, with a `step <text>` span per step that runs; the HTTP requests and the calls to a plugin that a step or the cleanup makes nest under them, in the scenario's trace. A plugin continues that trace and sends its spans back, so they land in the scenario's file. The plugins start before the root span: each call of their start, for their sentences and settings schema and `Configure`, is a trace of its own, written to the run's file when the run starts.

## A run

{{ <diagram src="seq-run" alt="A sequence over time. The operator runs sauron run with a path and a report directory. The entry point executes the root command with the drain; the commands load the configuration and require the credentials, then execute the run use case. The application starts: the plugin registry launches every plugin, checks each one's settings against its schema, then configures each with its resolved settings. The use case runs the plan on the execution service, which discovers and parses every feature file and has the report directory refused if it is not empty, then writes the run's overview. For each suite, groups first, the execution service admits it once its permits are free and runs it on godog; each scenario's steps are bound by the scenario initializer, and every event rewrites the files it changed. When the run finishes the verdict is written; the result goes back to the commands, which print the final table, the failures, the totals and the report directory. The application stops and closes the plugins; the exit code is non-zero when a feature file did not pass." /> }}

A run is one `sauron run`; a workflow run is what an engine starts, and one run may follow many.

1. **The command.** {{ <ref id="cmp.run.main" /> }} runs the root command on a context that signals cancel, with the drain. {{ <ref id="cmp.run.cmd" /> }} loads the configuration and requires the credentials; a failure is one error line, before the application exists.
2. **The application starts** with tracing, the integration and the plugins. {{ <ref id="cmp.host.registry" /> }} launches every declared plugin, checks each one's settings against its schema, then configures each; see [A plugin call](@/architecture/containers/sauron-plugin.md#a-plugin-call).
3. **The plan.** {{ <ref id="cmp.run.execution" /> }} gets the request, with the progress table as a monitor. It discovers the feature files and parses every one before anything runs; a file that cannot be read, a scenario in two groups, or a report directory that is not empty fails the run with no result.
4. **The suites.** The run plans one suite per group and one for the scenarios in no group, announces every planned scenario, then admits the suites in order, groups first by name. A suite holds as many permits as its concurrency; while they are not free, its scenarios show `Waiting`.
5. **The scenarios.** godog runs each scenario of an admitted suite. {{ <ref id="cmp.int.initializer" /> }} binds its steps; each step runs as in [A step](#a-step), and the scenario's cleanup runs whatever its outcome. Every event reaches the monitors masked and one at a time, and the files it changed in the report are rewritten.
6. **The end.** The run's `overview.yaml` gets its verdict. The command prints the final table, `Failures:`, the totals and `Report: <report-dir>`. The application stops, which closes every plugin, and the exit code is non-zero when a feature file did not pass.

`validate` parses and checks the steps against the catalog and reaches no Git host or engine; `vocabulary` reads the catalog's sentences. Both launch the plugins without configuring them. A report file that cannot be written changes no scenario's outcome, but the run's verdict is then `failed`.

{% <deep title="For engineers: the types of a run"> %}
`app.Execute` builds the command's graph, starts it, calls the run use case and stops it, even on failure. The plan is a `service.ExecutionPlan`; the events are `RunStarted`, `ScenarioWaiting`, `ScenarioStarted`, `StepStarted`, `StepFinished`, `ScenarioFactsChanged`, `ScenarioFinished`, `RunDraining` and `RunFinished`, delivered to every `service.Monitor`. `ExecutionResult.Passed` decides the exit code.
{% </deep> %}

## A step

{{ <diagram src="seq-step" alt="A sequence over time. The execution service announces that the step started and the report directory's files are rewritten. It calls the step function with the step's text values and block. The runtime opens the State's step scope, fills each dynamic value and converts or decodes each value to the method's parameter. If a value does not fill, convert or decode, the step's error names it and the method is not called. Otherwise the runtime invokes the sentence's method on the driver, which calls the API of the Git host or the engine with the scenario's context; as soon as the step changes the engine facts, the scenario initializer reports them and the scenario's overview.yaml is rewritten; then an expectation waits until it holds or the context is done. The runtime seals the State and returns the step's error, or none; the step's end is announced and the files are rewritten again." /> }}

1. **The events.** {{ <ref id="cmp.run.execution" /> }} announces each step before and after it, those skipped after a failure included. Each step that runs has a span under the scenario's; a step skipped after a failure has none.
2. **The values.** The step function {{ <ref id="cmp.int.runtime" /> }} made takes only text and the block. It opens the State's step scope, fills each dynamic value, then converts or decodes each value to the method's parameter. A value that does not convert fails the step, naming its placeholder, before the method runs.
3. **The call.** The method the sentence is bound to runs: one of the scenario's driver from {{ <ref id="cmp.int.providers" /> }} or of its toolkit, or, for a plugin's sentence, the plugin ([A plugin call](@/architecture/containers/sauron-plugin.md#a-plugin-call)). It gets the scenario's context as it is, with no timeout of its own; an expectation from {{ <ref id="cmp.int.lifecycle" /> }} keeps checking until it holds or that context is done.
4. **The facts.** When the step changes the branch, the commit, the merge request, the last Git event or the workflow runs, {{ <ref id="cmp.int.initializer" /> }} reports them before the step ends, and the scenario's `overview.yaml` is rewritten, so a workflow run's URL is there while the step still waits on it.
5. **The end.** The State is sealed and the method's error returned. A failed step skips the rest of the scenario; the cleanup still runs.

The State can be written only while a step runs. A step no sentence matches errors its scenario, naming the step; a Git-only sentence on Argo Workflows fails with the reason. The scenario's timeout bounds every step, and is lifted before the cleanup.

{% <deep title="For engineers: the types of a step"> %}
The binder converts with `step.Convert` or a table decoder and calls the bound method through a `runtime.Invoker`. A step no sentence matches fails with `service.ErrNotImplemented`; a Git-only sentence on another engine with `integration.ErrNotGitEngine`. The facts travel as `ScenarioFactsChanged`, between `StepStarted` and `StepFinished`.
{% </deep> %}

## Drain and cancel

{{ <diagram src="state-drain" alt="A state diagram of sauron run. It starts in Starting, where the application starts and the plugins launch and are configured; a first SIGINT or a SIGTERM there cancels the command and it goes to Stopping. From Starting it goes to Running, where the use case runs and suites are admitted as permits free. A first SIGINT goes to Draining: no further scenario starts, and running scenarios finish their steps and clean up. A SIGTERM from Running, or a second SIGINT or a SIGTERM from Draining, goes to Cancelled: scenarios not started are skipped, the running step fails and cleanup still runs. Running, Draining and Cancelled each go to Stopping once their suites finish or return; Stopping stops the application and closes the plugins. From Cancelled, a further SIGINT, whose default handling is restored, kills the process." /> }}

**Signals.** {{ <ref id="cmp.run.main" /> }} turns signals into a drain and a cancel: the first SIGINT drains, the second SIGINT or any SIGTERM cancels, and SIGINT's default handling is then restored, so the next one kills the process. {{ <ref id="cmp.run.cmd" /> }} hands the drain to every run.

**Only a running run drains.** A first SIGINT while `run` starts and configures its plugins, while it stops, or in `validate` or `vocabulary`, cancels the command instead.

**Draining.** {{ <ref id="cmp.run.execution" /> }} stops admitting suites. A suite not yet admitted is finished without running: its scenarios are skipped as drained, with no hook and no folder. Inside an admitted suite, the scenarios that had not started are skipped as drained. Running scenarios keep the run's context, so they finish their steps and clean up. The run's `overview.yaml` records `drained` and `drainedAt`.

**Cancelled.** The run's context ends. Scenarios that had not started are skipped as cancelled, or as drained when a drain reached them first, and the step running in each scenario fails. The cleanup runs on a context cut from that cancellation, so it still undoes what the scenario created. A local program a cancelled step started gets SIGTERM, then SIGKILL after 5s.

A skipped scenario has the outcome `skipped` with the reason `drained` or `cancelled`. One that ran out of its own time fails as `timed-out`, which no signal causes. The report is rewritten as the run goes, so a run that is drained, cancelled or killed leaves what it reached.

## Components

- [CLI run pipeline](@/architecture/components/cli-run-pipeline.md): the entry point, the commands, the configuration, the application core, telemetry, the use cases and the execution service.
- [CLI integration](@/architecture/components/cli-integration.md): the sentences, the catalog, the runtime, the scenario initializer and the built-in providers and toolkit.
- [CLI plugin host](@/architecture/components/plugin-host.md): how the CLI launches, checks, configures and calls the plugins.
