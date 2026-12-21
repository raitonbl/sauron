+++
title = "Running a project"
description = "How sauron run takes a feature file or a project from the command to its verdict: the entry point, the commands, the configuration, the application graph, the use cases and the plan runner."
weight = 10

[extra]
kind = "view"
audience = ["developer", "security"]
view = "c3"
diagram = "c3-cli-run-pipeline"

[[extra.elements]]
id = "cmp.run.main"
name = "Entry point"
type = "Component"
role = "Holds the build's name, version and commit. Builds the root context, turns SIGINT and SIGTERM into a cancel, or into the server's stop while `serve` serves, and runs the root command on that context."
details = "Go. Package `cmd` of the CLI module. `escalatingSignals` returns the context and the stop channel: the first signal cancels the context, or, while `serve` serves, closes the channel, which `serve` reads as its stop; the next signal cancels the context, and the one after ends the process, killing the step programs first and exiting with status 130 ([Signals](@/reference/commands.md#signals)). The channel reaches the root command through `cmd.WithDrain`. A command that ends cancelled exits with status 3, and `exitStatus` maps every other error to its status ([Exit status](@/reference/commands.md#exit-status))."

[[extra.elements]]
id = "cmp.run.cmd"
name = "Commands"
type = "Component"
role = "The commands. `serve` serves the web app; run, validate, show vocabulary and export vocabulary each bind their flags, load the configuration, build their graph on the application core, start it, open the command's root span, call a sub-function with the use case, stop the graph even on failure, mask the error they return, and print the result: run's lines on the error output and its closing line, validate's verdict, the vocabulary document. version prints the build and the version of the server it reaches."
details = "Go. Package `internal/cmd`. `configFlags.load` is the one way a command loads the configuration: `config.Load`, then `Configuration.Require`. It runs before any graph exists, so a failure is the command's own error, one line. `serve` and `run` require the credentials, `validate` and the vocabulary commands require none, and `version` loads the configuration only to find the server's port. `execute` builds the command's one `SecretMask` and the application on the base graph, starts it, calls the sub-function and stops it, within 15 seconds."

[[extra.elements]]
id = "cmp.run.config"
name = "Configuration"
type = "Component"
role = "Loads the configuration from the file, the environment, --set and the flags before any graph exists, the file strictly decoded and unknown keys refused from every source. Checks what a command requires beyond the structure, and gives the credential-free view and the secret mask, which starts with the credentials and takes further secrets at run time."
details = "Go. Package `internal/app/config`. `Load` reads the sources, `Configuration.Require` runs the command's requirements, `config.Credentials` is the one requirement, `Configuration.Public` is the credential-free view and `SecretMask` is the mask."

[[extra.elements]]
id = "cmp.run.app"
name = "Application core"
type = "Component"
role = "The graph every command but version builds: the build, the loaded configuration, the one secret mask, telemetry, the HTTP client and the process's tree of pools, one without a limit and its parts for scenarios, plugin starts and suites. The commands build their graph on it."
details = "Go. Package `internal/app`. Its base graph builds the command's one `SecretMask` from the configuration and supplies the build and the configuration. The logger, the tracer, the plan runner, the validate use case and the plugin registry take that instance, so a sensitive plugin setting the registry adds at start is masked in every output from then on; no other code builds a mask."

[[extra.elements]]
id = "cmp.run.telemetry"
name = "Telemetry"
type = "Component"
role = "The ECS logger and the tracer. For run, records spans, masks secrets in them and in log lines with the graph's mask, routes both to the report's traces.jsonl and logs.jsonl by trace id, and prints spans on the error output when OTEL_TRACES_EXPORTER is console. It exports nothing else: any other value is ignored."
details = "Go, OpenTelemetry. Package `internal/app/telemetry`. Only runs trace: tracing is switched on where the run is executed (`app.WithTracing()`, which passes `telemetry.WithTracing()` to the telemetry package). `TraceFileRouter` maps a trace id to the files of a folder."

[[extra.elements]]
id = "cmp.run.usecase"
name = "Use cases"
type = "Component"
role = "The use cases: one for each thing a command or a page of the web app asks for. Run hands its request to the plan runner; validate parses with the same parser and discovery and checks every step against the catalog; the vocabulary use case builds the vocabulary document; the others serve the web app (the executions, the configuration, the plugins, a scenario's logs and traces)."
details = "Go. Packages `internal/app/usecase`, `internal/execution/usecase`, `internal/project/usecase` and `internal/console/usecase`, each flat, with one `UseCase[R, O]` contract. The run's graph adds the integration and the plugins with their Configure stage (`plugin.WithConfigure()`); tracing is switched on where the run is executed, not in the graph. The validate use case launches the plugins and checks their settings without configuring them; the vocabulary use case launches them and reads their sentences only (`plugin.WithoutSettings()`). `validate` returns each file's error through the mask before the command prints it."

[[extra.elements]]
id = "cmp.run.service"
name = "Service contracts"
type = "Component"
role = "The contracts of the service layer only: the runner, discovery and parser contracts, the contract that binds a scenario's steps, the plan, the discovered model and the events."
details = "Go. Package `internal/execution/service`. The contracts are `Runner`, `DiscoveryService` and `FeatureParser`; the binding contract is `ScenarioInitializer`. The plan carries the bus the run publishes its events on and the observers attached to it before the run starts."

[[extra.elements]]
id = "cmp.run.discovery"
name = "Discovery and parser"
type = "Component"
role = "Resolves one path into its feature files, the file itself or the .feature files directly inside a project and one folder down, and parses each, recording each scenario's group and each step's keyword as written."
details = "Go, Gherkin. Package `internal/execution/service/discovery`, which holds the `DiscoveryService` and the `FeatureParser`."

[[extra.elements]]
id = "cmp.run.execution"
name = "Plan runner"
type = "Component"
role = "Runs one plan: plans the suites, starts every suite at once within the run's slots, runs each on the scenario runner, wraps every scenario in its decorators (slot, spans, events, timeout), publishes the events and writes the report directory."
details = "Go. Package `internal/execution/service/runner`. The `Runner` makes one run per call, never reused: a run owns its folder, slots, bus and report, and runs its suites on the process's pool for suites. Its parts are the run's admission (what a drain or a cancel stops), the suite runner, the decorators, the event publishers and the report writer (`report.Writer`, in the sub-package `internal/execution/service/runner/report`). A run publishes on one bus, which delivers each event to the plan's observers (`run` attaches the printer of its lines) and the report writer, after the run's publish has masked the event's error."
+++

Running a project is what the [Sauron CLI](@/concepts/architecture/sauron-cli/_index.md) does for one `sauron run`: it starts when the operator runs the command on a feature file or a project, and ends when the command has printed the result and exits. A run is one `sauron run`; a workflow run is what an engine starts, and one run may follow many.

Its component view opens the CLI at its run pipeline: the path from a command to its result. A command loads its configuration first, then runs its use case in an application graph that starts and stops around it. The use cases see contracts only, and the plan runner owns a run: suites, slots, events and the report.

{{ <ref id="cmp.int.initializer" /> }} and {{ <ref id="cmp.int.catalog" /> }} belong to [Executing a step](@/concepts/architecture/sauron-cli/executing-a-step.md), which follows each step of a scenario, and are shown where the pipeline reaches them. The plugins start and stop as in [Hosting plugins](@/concepts/architecture/sauron-cli/hosting-plugins.md), and [Cancel and kill](@/concepts/architecture/sauron-cli/drain-and-cancel.md) shows the signals.

{{ <diagram src="c3-cli-run-pipeline" alt="Inside the Sauron CLI: the operator runs a command and sends signals to the entry point, which executes the commands. The commands load the configuration, execute their function with the use case in the application core's graph, add the options of the use cases, the discovery and parser and the plan runner, build the request and call the use case with it inside the drain, and print to the operator. The application core builds the graph with telemetry. The use cases call the service contracts and check steps with the catalog. The plan runner and the discovery and parser implement the contracts; the plan runner discovers and parses the feature files, binds every scenario's steps with the scenario initializer, which implements the binding contract, records its spans with telemetry and opens each scenario's files through it, and writes overview.yaml and bdd.txt to the report directory; telemetry writes traces.jsonl and logs.jsonl to it." /> }}

The {{ <ref id="ctx.operator" /> }} runs a command and sends signals to the {{ <ref id="cmp.run.main" /> }}, which executes the root command with the drain. A command loads the {{ <ref id="cmp.run.config" /> }} and executes its function with the use case through the {{ <ref id="cmp.run.app" /> }}, adding to the graph the options of its use case and of the service packages it needs; it prints the run's lines on the error output, and the closing line, the verdicts and the documents on the output. The application core builds the graph with {{ <ref id="cmp.run.telemetry" /> }}, takes the use case from it and hands it to the command, which calls the {{ <ref id="cmp.run.usecase" /> }} with the request inside the drain.

A use case calls the {{ <ref id="cmp.run.service" /> }} through its contracts only, and checks steps with the {{ <ref id="cmp.int.catalog" /> }}. The {{ <ref id="cmp.run.execution" /> }} implements the runner and the {{ <ref id="cmp.run.discovery" /> }} the discovery and the parser, both injected as contracts. The plan runner discovers and parses the feature files with them, binds every scenario's steps with the {{ <ref id="cmp.int.initializer" /> }}, and writes the overviews and `bdd.txt` to the {{ <ref id="ctr.report" /> }}; it records the spans with telemetry's tracer and has telemetry write each scenario's traces and logs to that scenario's folder.

## The sequence

{{ <diagram src="seq-run" alt="A sequence over time. The operator runs sauron run with a path and a report directory. The entry point executes the root command with the drain; the commands load the configuration and require the credentials, then execute their function in the application core with the options of the run use case, the discovery and the plan runner. The application starts: the plugin registry launches every plugin, checks each one's settings against its schema, then configures each with its resolved settings. The application core calls the commands' function with the run use case from the graph, and the commands call the use case's Execute with the request, inside the drain. The use case runs the plan on the plan runner, which discovers and parses every feature file and has the report directory refused if it is not empty, then writes the run's overview. The plan runner starts every suite at once and runs each on the scenario runner, each scenario taking one of the run's slots; each scenario's steps are bound by the scenario initializer, and every event adds a line on the error output when it matters, while the files the events changed are rewritten as soon as the report writer has caught up, and a scenario's when it finishes. When the run finishes the verdict is written; the result goes back to the commands, which print the closing line and the report directory on the output, and return the function's error to the application core. The application stops and closes the plugins; the exit status is 1 when a feature file did not pass." /> }}

1. **The command.** {{ <ref id="cmp.run.main" /> }} runs the root command on a context that signals cancel. {{ <ref id="cmp.run.cmd" /> }} loads the configuration and requires the credentials; a failure is one error line, before the application exists.
2. **The application starts** with tracing, the integration and the plugins. {{ <ref id="cmp.host.registry" /> }} launches every declared plugin, checks each one's settings against its schema, then configures each; see [Hosting plugins](@/concepts/architecture/sauron-cli/hosting-plugins.md).
3. **The plan.** {{ <ref id="cmp.run.cmd" /> }} calls the command's function with the run use case from the graph, and the command calls {{ <ref id="cmp.run.usecase" /> }} with the request, inside the drain. {{ <ref id="cmp.run.execution" /> }} gets the plan, with the lines on the error output as an observer of its events. It discovers the feature files and parses every one before anything runs; a file that cannot be read, a scenario in two groups, or a report directory that is not empty fails the run before any scenario starts.
4. **The suites.** The run plans one suite per group and one for the scenarios in no group, announces every planned scenario, then starts every suite at once, the groups by name first. A group's scenarios run one at a time and the others up to the run's concurrency, all of them on the run's slots; a scenario that has no slot yet shows `PENDING`.
5. **The scenarios.** The scenario runner runs each scenario of a suite once it holds a slot. {{ <ref id="cmp.int.initializer" /> }} binds its steps; each step runs as in [Executing a step](@/concepts/architecture/sauron-cli/executing-a-step.md), and the scenario's cleanup runs whatever its outcome. Every event reaches the subscribers masked and one at a time, and the files the events changed in the report are rewritten as soon as the report writer has caught up, a scenario's files also when it finishes.
6. **The end.** The run's `overview.yaml` gets its verdict. The command prints the closing line and `Report: <report-dir>` on the output; the lines of the run were on the error output as it went. The application stops, which closes every plugin, and the exit status is 1 when a feature file did not pass ([Exit status](@/reference/commands.md#exit-status)).

`validate` and the vocabulary commands launch the plugins without configuring them, and reach no Git host or engine. The web app does the same when it starts, and launches and configures the plugins again in each execution's own graph.

{% <devlab.details summary="For engineers: the types of a run"> %}
`execute`, of `internal/cmd`, builds the command's graph on the base graph, starts it, calls the command's function with the run use case and stops it, even on failure. The plan is a `service.RunPlan`, its events are published on the plan's bus and delivered to every subscriber, and the final state the use case folds from them decides the exit status ([Exit status](@/reference/commands.md#exit-status)).
{% </devlab.details> %}

## Decisions this workflow follows {#decisions}

- {{ <ref id="ADR-0023" /> }}: **The command** runs on a context that the first signal cancels.
- {{ <ref id="ADR-0003" /> }}: **The command** loads the configuration, strictly decoded, before the application exists, and `run` requires the credentials.
- {{ <ref id="ADR-0002" /> }}: **The command** takes the repository, the engine and the scenario timeout from the configuration, never from a scenario.
- {{ <ref id="ADR-0024" /> }}: **The application starts** with the command's one secret mask: the errors the events carry reach the subscribers masked, and the rest of an event, a step's text and a scenario's facts, reaches them as it is.
- {{ <ref id="ADR-0028" /> }}: **The application starts** with tracing that writes spans to the report's files, and to the error output only on request.
- {{ <ref id="ADR-0017" /> }}: **The plan** goes from the command to the use case, which reaches the plan runner through the service contracts only.
- {{ <ref id="ADR-0001" /> }}: **The plan** starts with the feature files: each is parsed as Gherkin, with each scenario's group and each step's keyword recorded as written.
- {{ <ref id="ADR-0021" /> }}: **The suites** are one per group, run one scenario at a time, and one for the scenarios in no group, run in parallel.
- {{ <ref id="ADR-0022" /> }}: **The suites** start at once and their scenarios share the run's slots, within the process's limits.
- {{ <ref id="ADR-0025" /> }}: **The scenarios** publish every event on a bus that the lines on the error output, the report and the fold that decides the outcome subscribe to.
- {{ <ref id="ADR-0026" /> }}: **The scenarios** each have a trace, and telemetry files every span and log line in its scenario's folder by trace id.
- {{ <ref id="ADR-0010" /> }}: **The end** writes the verdict to the run's `overview.yaml`, which a script reads.
