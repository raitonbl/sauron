+++
title = "A run"
description = "One sauron run from the command line to its exit code: the configuration, the application and its plugins, discovery and parsing, the suites, the report and the result."
weight = 1

[extra]
kind = "view"
audience = ["developer", "operator", "security"]
level = "detail"
view = "sequence"
diagram = "seq-run"
+++

{{ <diagram src="seq-run" alt="A sequence over time. The operator runs sauron run with a path and a report directory. The entry point executes the root command with the drain; the commands load the configuration and require the credentials, then execute the run use case. The application starts: the plugin registry launches every plugin, checks each one's settings against its schema, then configures each with its resolved settings. The use case runs the plan on the execution service, which discovers and parses every feature file and has the report directory refused if it is not empty, then writes the run's overview. For each suite, groups first, the execution service admits it once its permits are free and runs it on godog; each scenario's steps are bound by the scenario initializer, and every event rewrites the files it changed. RunFinished writes the verdict; the result goes back to the commands, which print the final table, the failures, the totals and the report directory. The application stops and closes the plugins; the exit code is non-zero when a feature file did not pass." /> }}

{% <takeaways> %}
- Nothing runs until the configuration loads and every feature file parses; a non-empty report directory is refused after that, before any scenario runs.
- Suites are admitted one after another, groups first, and each runs on godog with its own concurrency.
- The report is rewritten on every event, so it shows what a stopped run reached.
{% </takeaways> %}

## What happens

1. **The command.** {{ <ref id="cmp.run.main" /> }} runs the root command on a context that signals cancel, with the drain channel. {{ <ref id="cmp.run.cmd" /> }} loads the configuration and requires the credentials; a failure is one error line, before any graph exists.
2. **The application starts.** `app.Execute` starts the graph of the run: telemetry with tracing, the integration and the plugins. {{ <ref id="cmp.host.registry" /> }} launches every declared plugin, checks each one's settings against its schema, then configures each with its resolved settings. See [A plugin call](@/architecture/runtime/a-plugin-call.md).
3. **The plan.** The run use case hands its request to {{ <ref id="cmp.run.execution" /> }}, with the progress table as the plan's monitor. The service discovers the feature files and parses every one before anything runs: a file that cannot be read, a scenario in two groups, or a report directory that is not empty fails the run with no result.
4. **The suites.** The run plans one suite per group and one for the scenarios in no group. It sends `RunStarted` with every planned scenario, then admits the suites in order, groups first by name. A suite holds as many permits as its concurrency and runs as a task of the run's own pool; while its permits are not free, its scenarios are `Waiting`.
5. **The scenarios.** godog runs each scenario of an admitted suite. {{ <ref id="cmp.int.initializer" /> }} binds its steps; each step runs as in [A step](@/architecture/runtime/a-step.md); the scenario's cleanup runs whatever its outcome. Every event reaches the monitors, masked, one at a time, and the report writer rewrites the files it changed in {{ <ref id="ctr.report" /> }}.
6. **The end.** `RunFinished` carries the run's error, and the run's `overview.yaml` gets its verdict. The command prints the final table, `Failures:`, the totals and `Report: <report-dir>`. The application stops, which closes every plugin, and the process exits non-zero when a feature file did not pass.

## Notes

**A run is a `sauron run`.** A workflow run is what an engine starts; one run of `sauron` may follow many of them.

**Only `run` does all of this.** `validate` parses and checks the steps with the catalog and calls no Git host or engine; `vocabulary` reads the catalog's definitions. Both launch the plugins without configuring them; `validate` checks their settings, `vocabulary` does not.

**A report write that fails** does not change a scenario's outcome: the writer keeps the first error and joins it to the run's, so the verdict is `failed`.

{% <deep title="Where this comes from"> %}
The CLI README's [Commands and flags](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#commands-and-flags), [Units of test](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#units-of-test), [Commands and use cases](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#commands-and-use-cases) and [Service layer](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#service-layer-internalservice); the files [run.go](https://github.com/Delfimarime/sauron/blob/main/cli/internal/service/execution/run.go), [suite_admission.go](https://github.com/Delfimarime/sauron/blob/main/cli/internal/service/execution/suite_admission.go) and [report.go](https://github.com/Delfimarime/sauron/blob/main/cli/internal/service/execution/report.go).
{% </deep> %}
