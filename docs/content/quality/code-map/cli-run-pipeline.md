+++
title = "CLI run pipeline"
description = "Code map for contributors: the CLI from a command to its result, through the entry point and its signals, the commands, the configuration, the application graph, the use cases and the service layer."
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
technology = "Go, cli/cmd"
does = "Holds the build's name, version and commit. Builds the root context, turns SIGINT and SIGTERM into a drain and a cancel (escalatingSignals) and runs the root command on that context with the drain."
source = "cli/README.md#entry-point-and-wiring"

[[extra.elements]]
id = "cmp.run.cmd"
name = "Commands"
type = "Component"
technology = "Go, cobra, internal/cmd"
does = "The cobra commands. run, validate and vocabulary each bind their flags, load the configuration with loadConfig, call app.Execute with a sub-function and the use case, and print the result: run's progress and final tables, the vocabulary document or page. version prints the build."
source = "cli/README.md#commands-and-use-cases"

[[extra.elements]]
id = "cmp.run.config"
name = "Configuration"
type = "Component"
technology = "Go, viper, internal/app/config"
does = "Loads the Configuration from the file, the environment, --set and the flags before any graph exists, the file strictly decoded and unknown keys refused from every source; checks what a command requires beyond the structure (config.Credentials); gives the credential-free view and the secret mask (SecretMask), which starts with the credentials and takes further secrets at run time."
source = "cli/README.md#entry-point-and-wiring"

[[extra.elements]]
id = "cmp.run.app"
name = "Application core"
type = "Component"
technology = "Go, fx, internal/app"
does = "The graph every command shares: the build, the loaded configuration, the one secret mask, telemetry, the HTTP client and the worker pool. app.Execute builds the mask, starts the graph with the command's options, calls the use case, stops it even on failure, opens the command's root span, and masks the error it returns."
source = "cli/README.md#entry-point-and-wiring"

[[extra.elements]]
id = "cmp.run.telemetry"
name = "Telemetry"
type = "Component"
technology = "Go, zap, OpenTelemetry, internal/app/telemetry"
does = "The ECS logger and the tracer. For run, records spans, masks secrets in them and in log lines with the graph's mask, routes both to the report's traces.jsonl and logs.jsonl by trace id (TraceFileRouter), and prints spans on stderr when OTEL_TRACES_EXPORTER is console. It exports nothing else: any other value is ignored."
source = "cli/README.md#entry-point-and-wiring"

[[extra.elements]]
id = "cmp.run.usecase"
name = "Use cases"
type = "Component"
technology = "Go, internal/usecase"
does = "One UseCase[R, O] per command. Run hands its request to the ExecutionService; validate parses with the same parser and discovery and checks every step against the catalog; vocabulary builds the vocabulary document."
source = "cli/README.md#commands-and-use-cases"

[[extra.elements]]
id = "cmp.run.service"
name = "Service contracts"
type = "Component"
technology = "Go, internal/service"
does = "The contracts of the service layer only: the ports ExecutionService, DiscoveryService and FeatureParser, the ScenarioInitializer port, the ExecutionPlan, the ExecutionResult, the discovered model, the events and Monitor."
source = "cli/README.md#service-layer-internalservice"

[[extra.elements]]
id = "cmp.run.discovery"
name = "Discovery and parser"
type = "Component"
technology = "Go, cucumber/gherkin, internal/service/discovery"
does = "Resolves one path into its feature files, the file itself or the .feature files directly inside a book, and parses each, recording each scenario's group and each step's keyword as written."
source = "cli/README.md#service-layer-internalservice"

[[extra.elements]]
id = "cmp.run.execution"
name = "Execution service"
type = "Component"
technology = "Go, godog, internal/service/execution"
does = "Runs one plan: plans the suites, admits whole suites by permits, runs each on godog, wraps every scenario in its decorators (admission, spans, events, timeout), notifies the monitors of the events and writes the report directory."
source = "cli/README.md#service-layer-internalservice"
+++

{{ <diagram src="c3-cli-run-pipeline" alt="Inside the Sauron CLI: the operator runs a command and sends signals to the entry point, which executes the commands. The commands load the configuration, execute the use case through the application core and print to the operator. The application core builds telemetry and calls the use cases, which call the service contracts and check steps with the catalog. The execution service and the discovery and parser implement the contracts; the execution service discovers and parses the feature files, binds every scenario's steps with the scenario initializer, which implements the initializer port, and writes overview.yaml and bdd.txt to the report directory; telemetry writes traces.jsonl and logs.jsonl to it." /> }}

{% <takeaways> %}
- A command loads its configuration first, then runs its use case in an application graph that starts and stops around it.
- The use cases see contracts only: discovery, execution and the scenario initializer meet through `internal/service`.
- The execution service owns a run: suites, permits, events and the report.
{% </takeaways> %}

## Legend

Each box inside the dashed boundary is a component of {{ <ref id="ctr.cli" /> }}, named by its Go package. {{ <ref id="cmp.int.initializer" /> }} and {{ <ref id="cmp.int.catalog" /> }} belong to [CLI integration](@/quality/code-map/cli-integration.md) and are shown where the pipeline reaches them. An arrow reads from its tail to its head; "implements" points from an implementation to the contract it implements.

## Relationships

| From | To | What |
|---|---|---|
| {{ <ref id="ctx.operator" /> }} | {{ <ref id="cmp.run.main" /> }} | Runs a command; sends SIGINT and SIGTERM |
| {{ <ref id="cmp.run.main" /> }} | {{ <ref id="cmp.run.cmd" /> }} | Executes the root command on the root context, with the drain (`cmd.WithDrain`) |
| {{ <ref id="cmp.run.cmd" /> }} | {{ <ref id="cmp.run.config" /> }} | `loadConfig`: `config.Load`, then `Configuration.Require` |
| {{ <ref id="cmp.run.cmd" /> }} | {{ <ref id="cmp.run.app" /> }} | `app.Execute` with the use case's options (`usecase.New<Name>FxOptions`) and the service layer it needs |
| {{ <ref id="cmp.run.app" /> }} | {{ <ref id="cmp.run.usecase" /> }} | Calls the use case once the graph has started |
| {{ <ref id="cmp.run.usecase" /> }} | {{ <ref id="cmp.run.service" /> }} | Calls the ports; `usecase` imports the contracts only |
| {{ <ref id="cmp.run.usecase" /> }} | {{ <ref id="cmp.int.catalog" /> }} | `Catalog.Check` for validate, `Catalog.Definitions` for vocabulary |
| {{ <ref id="cmp.run.execution" /> }} | {{ <ref id="cmp.run.discovery" /> }} | Discovery and parsing, injected as contracts |
| {{ <ref id="cmp.run.execution" /> }} | {{ <ref id="cmp.int.initializer" /> }} | The injected `service.ScenarioInitializer`, wrapped by the run's decorators |
| {{ <ref id="cmp.run.execution" /> }}, {{ <ref id="cmp.run.telemetry" /> }} | {{ <ref id="ctr.report" /> }} | `reportDirectoryWriter` writes the overviews and `bdd.txt`; the `TraceFileRouter` writes the traces and logs |

## Notes

**The configuration comes before the graph.** A command loads it with [flags_config.go](https://github.com/Delfimarime/sauron/blob/main/cli/internal/cmd/flags_config.go) and [load.go](https://github.com/Delfimarime/sauron/blob/main/cli/internal/app/config/load.go); a failure is the command's error, one line with no fx event log. `run` requires the credentials, `validate` and `vocabulary` require none, and `version` loads nothing.

**Only `run` traces.** `usecase.NewRunFxOptions` adds `telemetry.WithTracing()`, the integration and the plugins with their Configure stage. The validate use case launches the plugins and checks their settings without configuring them; the vocabulary use case launches them and reads their sentences only (`plugin.WithoutSettings()`).

**One run, one state.** The `ExecutionService` ([service.go](https://github.com/Delfimarime/sauron/blob/main/cli/internal/service/execution/service.go)) makes one `run` ([run.go](https://github.com/Delfimarime/sauron/blob/main/cli/internal/service/execution/run.go)) per call, never reused, which owns its folder, permits, pool of suites, monitor and report. Suite admission is in [suite_admission.go](https://github.com/Delfimarime/sauron/blob/main/cli/internal/service/execution/suite_admission.go), the godog runner in [suite_runner.go](https://github.com/Delfimarime/sauron/blob/main/cli/internal/service/execution/suite_runner.go), the decorators in [decorators.go](https://github.com/Delfimarime/sauron/blob/main/cli/internal/service/execution/decorators.go), the events in [event_tracker.go](https://github.com/Delfimarime/sauron/blob/main/cli/internal/service/execution/event_tracker.go), the monitors in [monitors.go](https://github.com/Delfimarime/sauron/blob/main/cli/internal/service/execution/monitors.go) and the report in [report.go](https://github.com/Delfimarime/sauron/blob/main/cli/internal/service/execution/report.go).

**One mask, every output.** `app.Execute` builds the secret mask once and supplies it to the graph beside the build and the configuration. The logger, the tracer, the execution service, the validate use case and the plugin registry take that instance, so a sensitive plugin setting the registry adds at start is masked in every output from then on. The run notifies one monitor, the result collector, the command's progress table and the report writer, behind serialized delivery and `withSecretMaskingDecorator`; `validate` returns each file's error through the mask before the command prints it.

{% <deep title="Where this comes from"> %}
The CLI README's [Entry point and wiring](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#entry-point-and-wiring), [Commands and use cases](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#commands-and-use-cases) and [Service layer](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#service-layer-internalservice); the packages [cli/cmd](https://github.com/Delfimarime/sauron/tree/main/cli/cmd), [internal/cmd](https://github.com/Delfimarime/sauron/tree/main/cli/internal/cmd), [internal/app](https://github.com/Delfimarime/sauron/tree/main/cli/internal/app), [internal/usecase](https://github.com/Delfimarime/sauron/tree/main/cli/internal/usecase) and [internal/service](https://github.com/Delfimarime/sauron/tree/main/cli/internal/service).
{% </deep> %}

## Zoom

[A run](@/architecture/runtime/a-run.md) follows these components through one `sauron run`; [Drain and cancel](@/architecture/runtime/drain-and-cancel.md) shows what the signals do to it.
