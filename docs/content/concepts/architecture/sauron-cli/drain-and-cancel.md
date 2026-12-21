+++
title = "Cancel and kill"
description = "What SIGINT and SIGTERM do to sauron run: the first signal cancels the run, so no further scenario starts and the running step fails; its cleanup still runs; the next signal ends the process."
weight = 40

[extra]
kind = "view"
audience = ["operator", "developer", "security"]
view = "state"
diagram = "state-drain"
+++

Cancel and kill is what the [Sauron CLI](@/concepts/architecture/sauron-cli/_index.md) does when the operator sends `sauron run` a signal: it starts with the first SIGINT or SIGTERM, and ends when the application has stopped, or when a further signal ends the process. It acts on [Running a project](@/concepts/architecture/sauron-cli/running-a-project.md): the suites the run starts and the scenarios they run, whose steps run as in [Executing a step](@/concepts/architecture/sauron-cli/executing-a-step.md). The plugins close as in [Hosting plugins](@/concepts/architecture/sauron-cli/hosting-plugins.md).

The view below shows the states of one `sauron run` and the signal behind each transition. This workflow has no component view of its own: its components are drawn on Running a project and Executing a step, and the table below the states lists them.

{{ <diagram src="state-drain" alt="A state diagram of sauron run. It starts in Starting, where the application starts and the plugins launch and are configured; a first SIGINT or SIGTERM there cancels the command and it goes to Stopping. From Starting it goes to Running, where the use case runs and the run's suites run. A first SIGINT or SIGTERM goes to Cancelled: scenarios not started end cancelled, the running step fails and cleanup still runs. Running and Cancelled each go to Stopping once their suites finish or return; Stopping stops the application and closes the plugins. From Starting, Cancelled or Stopping, a second signal kills the step programs still running and ends the process with status 130." /> }}

**Signals.** {{ <ref id="cmp.run.main" /> }} turns the first SIGINT or SIGTERM into a cancel, and the next signal ends the process, as [Signals](@/reference/commands.md#signals) says. No signal drains a run: a run that should let its running scenarios finish is stopped from the web app instead.

**Cancelled.** The run's context ends. Scenarios that had not started end cancelled, and the step running in each scenario fails. The cleanup of {{ <ref id="cmp.int.initializer" /> }} runs on a context cut from that cancellation, so it still undoes what the scenario created. A local program a cancelled step started with the {{ <ref id="cmp.int.toolkit" /> }} gets SIGTERM, then SIGKILL after 5s. The run ends `STOPPED`, and `run` exits with status 3.

**Stopping.** Once the use case returns, whether the run finished or was cancelled, {{ <ref id="cmp.run.cmd" /> }} stops the application on a context the cancel does not end, which still closes every plugin. The stop is given 15 seconds; past that the command ends with an error that says the stop ran out of time, and a non-zero exit code.

A scenario that never started has the outcome `cancelled` and an error that starts with `runner: run cancelled`. One that ran out of its own time fails as `timed-out`, which no signal causes. The report is rewritten as the run goes, so a run that is cancelled or killed leaves what it reached. Reports written while a first SIGINT drained a run keep the reason `drained` and the error `runner: run drained`.

| Element | Type | Role | Details |
|---|---|---|---|
| {{ <ref id="cmp.run.main" /> }} | Component | Turns SIGINT and SIGTERM into a cancel, and ends the process on the next signal | Go. `escalatingSignals`: the first signal cancels the root context, and the next kills the step programs and exits with status 130; only `serve` turns its first signal into the server's stop |
| {{ <ref id="cmp.run.cmd" /> }} | Component | Maps the run's outcome to the exit status, and stops the application once the use case returns, even after a cancel, within 15 seconds | Go. A cancelled run exits with status 3; `execute` stops the graph on a context the cancel does not end, with a 15-second deadline |
| {{ <ref id="cmp.run.execution" /> }} | Component | Skips the scenarios that had not taken a slot when the run is cancelled | Go. Its timeout decorator cuts the cleanup's context from the run's cancellation |
| {{ <ref id="cmp.int.initializer" /> }} | Component | Runs each scenario's cleanup, whatever its outcome | Go. Its cleanup undoes what the scenario created on a context cut from the scenario's cancellation |
| {{ <ref id="cmp.int.toolkit" /> }} | Component | Stops the local programs a cancelled step started | Go. A local program runs in a process group, which gets SIGTERM when the step's context ends, then SIGKILL after 5s |

## Decisions this workflow follows {#decisions}

The decisions below shape every transition of the states above.

- {{ <ref id="ADR-0023" /> }}: **Signals**: the first SIGINT or SIGTERM cancels, and the next signal ends the process, while every scenario that ran still cleans up.
- {{ <ref id="ADR-0037" /> }}: **Outcome**: a scenario that a cancel keeps from starting ends cancelled, with the cause as its error.
