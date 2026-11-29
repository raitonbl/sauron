+++
title = "Drain and cancel"
description = "What SIGINT and SIGTERM do to sauron run: the first SIGINT drains the run, so no further scenario starts and the running ones finish; the second SIGINT or any SIGTERM cancels it; the cleanup still runs."
weight = 4

[extra]
kind = "view"
audience = ["operator", "developer", "security"]
level = "detail"
view = "state"
diagram = "state-drain"
+++

Drain and cancel is what the [Sauron CLI](@/architecture/containers/sauron-cli/_index.md) does when the operator sends `sauron run` a signal: it starts with the first SIGINT or SIGTERM, and ends when the application has stopped, or when a further SIGINT kills the process. It acts on [Running a book](@/architecture/containers/sauron-cli/running-a-collection.md): the suites the run admits and the scenarios they run, whose steps run as in [Executing a step](@/architecture/containers/sauron-cli/executing-a-step.md). The plugins close as in [Hosting plugins](@/architecture/containers/sauron-cli/hosting-plugins.md).

The view below shows the states of one `sauron run` and the signal behind each transition. This workflow has no component view of its own: its components are drawn on Running a book and Executing a step, and the table below the states lists them.

{{ <diagram src="state-drain" alt="A state diagram of sauron run. It starts in Starting, where the application starts and the plugins launch and are configured; a first SIGINT or a SIGTERM there cancels the command and it goes to Stopping. From Starting it goes to Running, where the use case runs and suites are admitted as permits free. A first SIGINT goes to Draining: no further scenario starts, and running scenarios finish their steps and clean up. A SIGTERM from Running, or a second SIGINT or a SIGTERM from Draining, goes to Cancelled: scenarios not started are skipped, the running step fails and cleanup still runs. Running, Draining and Cancelled each go to Stopping once their suites finish or return; Stopping stops the application and closes the plugins. From Cancelled, a further SIGINT, whose default handling is restored, kills the process." /> }}

**Signals.** {{ <ref id="cmp.run.main" /> }} turns signals into a drain and a cancel: the first SIGINT drains, the second SIGINT or any SIGTERM cancels, and SIGINT's default handling is then restored, so the next one kills the process. {{ <ref id="cmp.run.cmd" /> }} hands the drain to every run.

**Only a running run drains.** A first SIGINT while `run` starts and configures its plugins, while it stops, or in `validate` or `vocabulary`, cancels the command instead.

**Draining.** {{ <ref id="cmp.run.execution" /> }} stops admitting suites. A suite not yet admitted is finished without running: its scenarios are skipped as drained, with no hook and no folder. Inside an admitted suite, the scenarios that had not started are skipped as drained. Running scenarios keep the run's context, so they finish their steps and clean up. The run's `overview.yaml` records `drained` and `drainedAt`.

**Cancelled.** The run's context ends. Scenarios that had not started are skipped as cancelled, or as drained when a drain reached them first, and the step running in each scenario fails. The cleanup of {{ <ref id="cmp.int.initializer" /> }} runs on a context cut from that cancellation, so it still undoes what the scenario created. A local program a cancelled step started with the {{ <ref id="cmp.int.toolkit" /> }} gets SIGTERM, then SIGKILL after 5s.

**Stopping.** Once the use case returns, whether the run finished, drained or was cancelled, {{ <ref id="cmp.run.app" /> }} stops the application on a context the cancel does not end, which still closes every plugin. The stop is given 15 seconds; past that the command ends with an error that says the stop ran out of time, and a non-zero exit code.

A skipped scenario has the outcome `skipped` with the reason `drained` or `cancelled`. One that ran out of its own time fails as `timed-out`, which no signal causes. The report is rewritten as the run goes, so a run that is drained, cancelled or killed leaves what it reached.

| Element | Type | Role | Details |
|---|---|---|---|
| {{ <ref id="cmp.run.main" /> }} | Component | Turns SIGINT and SIGTERM into a drain and a cancel | Go. `escalatingSignals`: the first SIGINT closes the drain; the second SIGINT or any SIGTERM cancels the root context, and the default handling is then restored |
| {{ <ref id="cmp.run.cmd" /> }} | Component | Drains a run only while its use case runs, and cancels the command at any other time | Go. `cmd.WithDrain` hands the drain to every command; `run` passes it in the run's request, and a drain while `run` starts or stops, or in `validate` or `vocabulary`, cancels the command |
| {{ <ref id="cmp.run.app" /> }} | Component | Stops the application once the use case returns, even after a cancel, within 15 seconds | Go. `app.Execute` stops the graph on a context the cancel does not end, with a 15-second deadline |
| {{ <ref id="cmp.run.execution" /> }} | Component | Stops admitting suites on a drain, skips the scenarios that had not started and records the drain in the run's `overview.yaml` | Go. A drain ends the run's admission and announces `RunDrainingEvent`; the steps and the cleanup keep the run's context. Its timeout decorator cuts the cleanup's context from the run's cancellation |
| {{ <ref id="cmp.int.initializer" /> }} | Component | Runs each scenario's cleanup, whatever its outcome | Go. Its cleanup undoes what the scenario created on a context cut from the scenario's cancellation |
| {{ <ref id="cmp.int.toolkit" /> }} | Component | Stops the local programs a cancelled step started | Go. A local program runs in a process group, which gets SIGTERM when the step's context ends, then SIGKILL after 5s |

## Decisions this workflow follows {#decisions}

The decision below shapes every transition of the states above.

- {{ <ref id="ADR-0016" /> }}: **Signals**: the first SIGINT drains, the second SIGINT or any SIGTERM cancels, and the next SIGINT kills, while every scenario that ran still cleans up.
