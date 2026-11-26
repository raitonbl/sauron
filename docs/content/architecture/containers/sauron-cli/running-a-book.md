+++
title = "Running a book"
description = "How sauron run takes a feature file or a book from the command to its verdict: the entry point, the commands, the configuration, the application graph, the use cases and the execution service."
weight = 1

[extra]
kind = "view"
audience = ["developer", "security"]
level = "detail"
view = "c3"
diagram = "c3-cli-run-pipeline"

[[extra.elements]]
id = "cmp.run.main"
name = "Entry point"
type = "Component"
role = "Holds the build's name, version and commit. Builds the root context, turns SIGINT and SIGTERM into a drain and a cancel and runs the root command on that context with the drain."
details = "Go. Package `cmd` of the CLI module. `escalatingSignals` returns the drain channel: the first SIGINT closes it, the second SIGINT or any SIGTERM cancels the context and the default handling is then restored, so a third SIGINT kills. The drain reaches the root command through `cmd.WithDrain`."
source = "cli/README.md#entry-point-and-wiring"

[[extra.elements]]
id = "cmp.run.cmd"
name = "Commands"
type = "Component"
role = "The cobra commands. run, validate and vocabulary each bind their flags, load the configuration, call the application core with a sub-function and the use case, and print the result: run's progress and final tables, the vocabulary document or page. version prints the build."
details = "Go, cobra. Package `internal/cmd`. `loadConfig` is the one way a command loads the configuration: `config.Load`, then `Configuration.Require`. It runs before any graph exists, so a failure is the command's own error, one line with no fx event log. `run` requires the credentials, `validate` and `vocabulary` require none, and `version` loads nothing."
source = "cli/README.md#commands-and-use-cases"

[[extra.elements]]
id = "cmp.run.config"
name = "Configuration"
type = "Component"
role = "Loads the configuration from the file, the environment, --set and the flags before any graph exists, the file strictly decoded and unknown keys refused from every source. Checks what a command requires beyond the structure, and gives the credential-free view and the secret mask, which starts with the credentials and takes further secrets at run time."
details = "Go, viper. Package `internal/app/config`. `Load` reads the sources, `Configuration.Require` runs the command's requirements, `config.Credentials` is the one requirement, `Configuration.Public` is the credential-free view and `SecretMask` is the mask."
source = "cli/README.md#entry-point-and-wiring"

[[extra.elements]]
id = "cmp.run.app"
name = "Application core"
type = "Component"
role = "The graph run, validate and vocabulary share (version builds none): the build, the loaded configuration, the one secret mask, telemetry, the HTTP client and the worker pool. Starts the graph with the command's options, opens the command's root span, calls the command's sub-function with the use case, stops the graph even on failure and masks the error it returns."
details = "Go, fx. Package `internal/app`. `app.Execute` builds the one `SecretMask` of the command and supplies it with the build and the configuration. The logger, the tracer, the execution service, the validate use case and the plugin registry take that instance, so a sensitive plugin setting the registry adds at start is masked in every output from then on; no other code builds a mask."
source = "cli/README.md#entry-point-and-wiring"

[[extra.elements]]
id = "cmp.run.telemetry"
name = "Telemetry"
type = "Component"
role = "The ECS logger and the tracer. For run, records spans, masks secrets in them and in log lines with the graph's mask, routes both to the report's traces.jsonl and logs.jsonl by trace id, and prints spans on the error output when OTEL_TRACES_EXPORTER is console. It exports nothing else: any other value is ignored."
details = "Go, zap, OpenTelemetry. Package `internal/app/telemetry`. Only `run` traces: its use case adds `telemetry.WithTracing()`. `TraceFileRouter` maps a trace id to the files of a folder."
source = "cli/README.md#entry-point-and-wiring"

[[extra.elements]]
id = "cmp.run.usecase"
name = "Use cases"
type = "Component"
role = "One use case per command. Run hands its request to the execution service; validate parses with the same parser and discovery and checks every step against the catalog; vocabulary builds the vocabulary document."
details = "Go. Package `internal/usecase`, flat, one `UseCase[R, O]` contract. `NewRunFxOptions` adds `telemetry.WithTracing()`, the integration and the plugins with their Configure stage. The validate use case launches the plugins and checks their settings without configuring them; the vocabulary use case launches them and reads their sentences only (`plugin.WithoutSettings()`). `validate` returns each file's error through the mask before the command prints it."
source = "cli/README.md#commands-and-use-cases"

[[extra.elements]]
id = "cmp.run.service"
name = "Service contracts"
type = "Component"
role = "The contracts of the service layer only: the ports, the initializer port, the plan, the result, the discovered model, the events and the monitor."
details = "Go. Package `internal/service`. The ports are `ExecutionService`, `DiscoveryService` and `FeatureParser`; the initializer port is `ScenarioInitializer`; the plan is `ExecutionPlan`, the result `ExecutionResult`, the discovered model `Feature` and `Scenario`, and the events are consumed through `Monitor`."
source = "cli/README.md#service-layer-internalservice"

[[extra.elements]]
id = "cmp.run.discovery"
name = "Discovery and parser"
type = "Component"
role = "Resolves one path into its feature files, the file itself or the .feature files directly inside a book, and parses each, recording each scenario's group and each step's keyword as written."
details = "Go, cucumber/gherkin. Package `internal/service/discovery`, which holds the `DiscoveryService` and the `FeatureParser`."
source = "cli/README.md#service-layer-internalservice"

[[extra.elements]]
id = "cmp.run.execution"
name = "Execution service"
type = "Component"
role = "Runs one plan: plans the suites, admits whole suites by permits, runs each on godog, wraps every scenario in its decorators (admission, spans, events, timeout), notifies the monitors of the events and writes the report directory."
details = "Go, godog. Package `internal/service/execution`. The `ExecutionService` makes one run per call, never reused: a run owns its folder, permits, pool of suites, monitor and report. Its parts are suite admission, the godog suite runner, the decorators, the event tracker, the monitors and the report writer (`reportDirectoryWriter`). A run notifies one monitor that broadcasts each event to the result collector, the command's progress table and the report writer, behind serialized delivery and `withSecretMaskingDecorator`."
source = "cli/README.md#service-layer-internalservice"
+++

Running a book is what the [Sauron CLI](@/architecture/containers/sauron-cli.md) does for one `sauron run`: it starts when the operator runs the command on a feature file or a book, and ends when the command has printed the result and exits. A run is one `sauron run`; a workflow run is what an engine starts, and one run may follow many.

Its component view opens the CLI at its run pipeline: the path from a command to its result. Each box is a component named by its Go package, and the table at the end of the page defines each one once. A command loads its configuration first, then runs its use case in an application graph that starts and stops around it. The use cases see contracts only: discovery, execution and the scenario initializer meet through the service contracts. The execution service owns a run: suites, permits, events and the report.

{{ <ref id="cmp.int.initializer" /> }} and {{ <ref id="cmp.int.catalog" /> }} belong to [Executing a step](@/architecture/containers/sauron-cli/executing-a-step.md), which follows each step of a scenario, and are shown where the pipeline reaches them. The plugins start and stop as in [Hosting plugins](@/architecture/containers/sauron-cli/hosting-plugins.md), and [Drain and cancel](@/architecture/containers/sauron-cli/drain-and-cancel.md) shows what the signals do to a run.

{{ <diagram src="c3-cli-run-pipeline" alt="Inside the Sauron CLI: the operator runs a command and sends signals to the entry point, which executes the commands. The commands load the configuration, execute their function with the use case in the application core's graph, add the fx options of the use cases, the discovery and parser and the execution service, build the request and call the use case with it inside the drain, and print to the operator. The application core builds the graph with telemetry. The use cases call the service contracts and check steps with the catalog. The execution service and the discovery and parser implement the contracts; the execution service discovers and parses the feature files, binds every scenario's steps with the scenario initializer, which implements the initializer port, records its spans with telemetry and opens each scenario's files through it, and writes overview.yaml and bdd.txt to the report directory; telemetry writes traces.jsonl and logs.jsonl to it." /> }}

The {{ <ref id="ctx.operator" /> }} runs a command and sends SIGINT and SIGTERM to the {{ <ref id="cmp.run.main" /> }}, which executes the root command on the root context, with the drain. A command loads the {{ <ref id="cmp.run.config" /> }} and executes its function with the use case through the {{ <ref id="cmp.run.app" /> }}, passing the options of the use case (`usecase.New<Name>FxOptions`) and of the service packages it needs (`discovery.NewFxOptions` for run and validate, `execution.NewFxOptions` for run); it prints the progress, the result and the errors to the operator, on the standard error and the standard output. The application core builds the graph with {{ <ref id="cmp.run.telemetry" /> }} and, once the graph has started, calls the command's sub-function with the use case; the command builds the request and calls the {{ <ref id="cmp.run.usecase" /> }} with it (`UseCase.Execute`), inside the drain. The application core does not call the use case itself: it only takes it from the graph.

A use case calls the {{ <ref id="cmp.run.service" /> }} through their ports, so the `usecase` package imports the contracts only. It also checks steps with the {{ <ref id="cmp.int.catalog" /> }}: `Catalog.Check` for validate, `Catalog.Definitions` for vocabulary. The {{ <ref id="cmp.run.execution" /> }} implements `ExecutionService`, and the {{ <ref id="cmp.run.discovery" /> }} implements `DiscoveryService` and `FeatureParser`, both injected as contracts. The execution service discovers and parses the feature files with them, and binds every scenario's steps with the {{ <ref id="cmp.int.initializer" /> }}, the injected `ScenarioInitializer` wrapped by the run's decorators.

The execution service writes the overviews and `bdd.txt` to the {{ <ref id="ctr.report" /> }} (`reportDirectoryWriter`). It records the scenario and step spans with telemetry's tracer and opens each scenario's files through telemetry's `TraceFileRouter`, by trace id, so that telemetry writes the traces and the logs to that scenario's folder.

## The sequence

{{ <diagram src="seq-run" alt="A sequence over time. The operator runs sauron run with a path and a report directory. The entry point executes the root command with the drain; the commands load the configuration and require the credentials, then execute their function in the application core with the options of the run use case, the discovery and the execution service. The application starts: the plugin registry launches every plugin, checks each one's settings against its schema, then configures each with its resolved settings. The application core calls the commands' function with the run use case from the graph, and the commands call the use case's Execute with the request, inside the drain. The use case runs the plan on the execution service, which discovers and parses every feature file and has the report directory refused if it is not empty, then writes the run's overview. For each suite, groups first, the execution service admits it once its permits are free and runs it on godog; each scenario's steps are bound by the scenario initializer, and every event rewrites the files it changed. When the run finishes the verdict is written; the result goes back to the commands, which print the final table, the failures, the totals and the report directory, and return the function's error to the application core. The application stops and closes the plugins; the exit code is non-zero when a feature file did not pass." /> }}

1. **The command.** {{ <ref id="cmp.run.main" /> }} runs the root command on a context that signals cancel, with the drain. {{ <ref id="cmp.run.cmd" /> }} loads the configuration and requires the credentials; a failure is one error line, before the application exists.
2. **The application starts** with tracing, the integration and the plugins. {{ <ref id="cmp.host.registry" /> }} launches every declared plugin, checks each one's settings against its schema, then configures each; see [Hosting plugins](@/architecture/containers/sauron-cli/hosting-plugins.md).
3. **The plan.** {{ <ref id="cmp.run.app" /> }} calls the command's function with the run use case from the graph, and the command calls {{ <ref id="cmp.run.usecase" /> }} with the request, inside the drain. {{ <ref id="cmp.run.execution" /> }} gets the plan, with the progress table as a monitor. It discovers the feature files and parses every one before anything runs; a file that cannot be read, a scenario in two groups, or a report directory that is not empty fails the run with no result.
4. **The suites.** The run plans one suite per group and one for the scenarios in no group, announces every planned scenario, then admits the suites in order, groups first by name. A suite holds as many permits as its concurrency; while they are not free, its scenarios show `Waiting`.
5. **The scenarios.** godog runs each scenario of an admitted suite. {{ <ref id="cmp.int.initializer" /> }} binds its steps; each step runs as in [Executing a step](@/architecture/containers/sauron-cli/executing-a-step.md), and the scenario's cleanup runs whatever its outcome. Every event reaches the monitors masked and one at a time, and the files it changed in the report are rewritten.
6. **The end.** The run's `overview.yaml` gets its verdict. The command prints the final table, `Failures:` with each failed scenario's error when one failed, the totals and `Report: <report-dir>`. The application stops, which closes every plugin, and the exit code is non-zero when a feature file did not pass.

`validate` parses and checks the steps against the catalog and reaches no Git host or engine; `vocabulary` reads the catalog's sentences. Both launch the plugins without configuring them. A report file that cannot be written changes no scenario's outcome, but the run's verdict is then `failed`.

{% <deep title="For engineers: the types of a run"> %}
`app.Execute` builds the command's graph, starts it, calls the command's function with the run use case and stops it, even on failure; that function, `runWith`, calls `UseCase.Execute` with the `usecase.RunRequest` the command built. The plan is a `service.ExecutionPlan`; the events are `RunStarted`, `ScenarioWaiting`, `ScenarioStarted`, `StepStarted`, `StepFinished`, `ScenarioFactsChanged`, `ScenarioFinished`, `RunDraining` and `RunFinished`, delivered to every `service.Monitor`. `ExecutionResult.Passed` decides the exit code.
{% </deep> %}

## Decisions this workflow follows {#decisions}

Each decision below shapes a step of the sequence above, named after its link.

- {{ <ref id="ADR-0016" /> }}: **The command** runs on a context that a signal cancels, with the drain a first SIGINT closes.
- {{ <ref id="ADR-0021" /> }}: **The command** loads the configuration, strictly decoded, before the application exists, and `run` requires the credentials.
- {{ <ref id="ADR-0003" /> }}: **The command** takes the repository, the engine and the scenario timeout from the configuration, never from a scenario.
- {{ <ref id="ADR-0014" /> }}: **The application starts** with the command's one secret mask: the errors the events carry reach the monitors masked, and the rest of an event, a step's text and a scenario's facts, reaches them as it is.
- {{ <ref id="ADR-0024" /> }}: **The application starts** with tracing that writes spans to the report's files, and to the error output only on request.
- {{ <ref id="ADR-0008" /> }}: **The plan** goes from the command to the use case, which reaches the execution service through the service contracts only.
- {{ <ref id="ADR-0026" /> }}: **The plan** starts with the feature files: each is parsed as Gherkin, with each scenario's group and each step's keyword recorded as written.
- {{ <ref id="ADR-0009" /> }}: **The suites** are one per group, run one scenario at a time, and one for the scenarios in no group, run in parallel.
- {{ <ref id="ADR-0010" /> }}: **The suites** are admitted whole by their permits, groups first by name.
- {{ <ref id="ADR-0012" /> }}: **The scenarios** send every event to the monitors: the progress table, the report and the run's result.
- {{ <ref id="ADR-0013" /> }}: **The scenarios** each have a trace, and telemetry files every span and log line in its scenario's folder by trace id.
- {{ <ref id="ADR-0011" /> }}: **The end** writes the verdict to the run's `overview.yaml`, which a script reads.
