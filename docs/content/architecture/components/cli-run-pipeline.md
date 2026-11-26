+++
title = "CLI run pipeline"
description = "The Sauron CLI from a command to its result: the entry point and its signals, the commands, the configuration, the application graph, the use cases and the service layer."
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
role = "The graph run, validate and vocabulary share (version builds none): the build, the loaded configuration, the one secret mask, telemetry, the HTTP client and the worker pool. Starts the graph with the command's options, opens the command's root span, calls the use case, stops the graph even on failure and masks the error it returns."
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

This view opens the [Sauron CLI](@/architecture/containers/sauron-cli.md) at its run pipeline: the path from a command to its result. Each box is a component named by its Go package, and the table at the end of the page defines each one once. A command loads its configuration first, then runs its use case in an application graph that starts and stops around it. The use cases see contracts only: discovery, execution and the scenario initializer meet through the service contracts. The execution service owns a run: suites, permits, events and the report.

{{ <ref id="cmp.int.initializer" /> }} and {{ <ref id="cmp.int.catalog" /> }} belong to [CLI integration](@/architecture/components/cli-integration.md) and are shown where the pipeline reaches them. [A run](@/architecture/containers/sauron-cli.md#a-run) follows these components through one `sauron run`, and [Drain and cancel](@/architecture/containers/sauron-cli.md#drain-and-cancel) shows what the signals do to it.

{{ <diagram src="c3-cli-run-pipeline" alt="Inside the Sauron CLI: the operator runs a command and sends signals to the entry point, which executes the commands. The commands load the configuration, execute the use case through the application core and print to the operator. The application core builds telemetry and calls the use cases, which call the service contracts and check steps with the catalog. The execution service and the discovery and parser implement the contracts; the execution service discovers and parses the feature files, binds every scenario's steps with the scenario initializer, which implements the initializer port, and writes overview.yaml and bdd.txt to the report directory; telemetry writes traces.jsonl and logs.jsonl to it." /> }}

The {{ <ref id="ctx.operator" /> }} runs a command and sends SIGINT and SIGTERM to the {{ <ref id="cmp.run.main" /> }}, which executes the root command on the root context, with the drain. A command loads the {{ <ref id="cmp.run.config" /> }} and executes its use case through the {{ <ref id="cmp.run.app" /> }}, passing the options of the use case (`usecase.New<Name>FxOptions`) and the service layer it needs; it prints the progress, the result and the errors to the operator, on the standard error and the standard output. The application core builds the graph with {{ <ref id="cmp.run.telemetry" /> }}, and calls the use case once the graph has started.

A use case calls the {{ <ref id="cmp.run.service" /> }} through their ports, so the `usecase` package imports the contracts only. It also checks steps with the {{ <ref id="cmp.int.catalog" /> }}: `Catalog.Check` for validate, `Catalog.Definitions` for vocabulary. The {{ <ref id="cmp.run.execution" /> }} implements `ExecutionService`, and the {{ <ref id="cmp.run.discovery" /> }} implements `DiscoveryService` and `FeatureParser`, both injected as contracts. The execution service discovers and parses the feature files with them, and binds every scenario's steps with the {{ <ref id="cmp.int.initializer" /> }}, the injected `ScenarioInitializer` wrapped by the run's decorators.

The execution service writes the overviews and `bdd.txt` to the {{ <ref id="ctr.report" /> }} (`reportDirectoryWriter`), and telemetry writes the traces and the logs to it (`TraceFileRouter`).
