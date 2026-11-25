+++
title = "Drain and cancel"
description = "What SIGINT and SIGTERM do to sauron run: the first SIGINT drains, a second SIGINT or a SIGTERM cancels, and a further SIGINT kills the process."
weight = 4

[extra]
kind = "view"
audience = ["operator", "developer"]
level = "detail"
view = "state"
diagram = "state-drain"
+++

{{ <diagram src="state-drain" alt="A state diagram of sauron run. It starts in Starting, where the application starts and the plugins launch and are configured; a first SIGINT or a SIGTERM there cancels the command and it goes to Stopping. From Starting it goes to Running, where the use case runs and suites are admitted as permits free. A first SIGINT goes to Draining: no further scenario starts, and running scenarios finish their steps and clean up. A SIGTERM from Running, or a second SIGINT or a SIGTERM from Draining, goes to Cancelled: scenarios not started are skipped, the running step fails and cleanup still runs. Running, Draining and Cancelled each go to Stopping once their suites finish or return; Stopping stops the application and closes the plugins. From Cancelled, a further SIGINT, whose default handling is restored, kills the process." /> }}

{% <takeaways> %}
- The first SIGINT drains: nothing new starts, and what runs finishes and cleans up.
- A second SIGINT, or any SIGTERM, cancels: the running step fails, and its scenario still cleans up.
- After a cancel, SIGINT has its default handling again, so the next one kills the process.
{% </takeaways> %}

## What happens

**Signals become a drain and a cancel.** {{ <ref id="cmp.run.main" /> }} turns the signals into the root context (`escalatingSignals`): the first SIGINT closes the drain channel, the second SIGINT or any SIGTERM cancels the context, and the default handling is then restored, so a further SIGINT kills. {{ <ref id="cmp.run.cmd" /> }} puts the drain in every run's request.

**Only a running run drains.** A first SIGINT while `run` starts and configures its plugins, while it stops, or in `validate` or `vocabulary`, cancels the command instead (`drainSignal`).

**Draining.** {{ <ref id="cmp.run.execution" /> }} watches the drain channel; when it closes, the run's admission ends and the run sends `RunDraining` once. A suite not yet admitted is finished without running: its scenarios are skipped as drained, with no hook and no folder. Inside an admitted suite, scenarios that had not started are skipped as drained. Running scenarios keep the run's context, so they finish their steps and clean up. The run's `overview.yaml` records `drained` and `drainedAt`.

**Cancelled.** The run's context ends. Scenarios that had not started are skipped as cancelled, or as drained when a drain reached them first, and the step running in each scenario fails. The cleanup runs on a context cut from the scenario's cancellation, so it still undoes what the scenario created. A local program a cancelled step started gets SIGTERM, then SIGKILL after 5s.

## Notes

**Outcomes.** A scenario skipped by a drain has the outcome `skipped` with the reason `drained`; by a cancel, the reason `cancelled`. A scenario that stopped at its own timeout fails as `timed-out`, which is not a signal.

**The report keeps what was reached.** The files are rewritten as the run goes, so a run that is drained, cancelled or killed leaves what it reached.

{% <deep title="Where this comes from"> %}
The CLI README's [Commands and flags](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#commands-and-flags) (Signals), [Entry point and wiring](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#entry-point-and-wiring), [Service layer](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#service-layer-internalservice) and [Report directory](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#report-directory); the files [signals.go](https://github.com/Delfimarime/sauron/blob/main/cli/cmd/signals.go), [cmd_root.go](https://github.com/Delfimarime/sauron/blob/main/cli/internal/cmd/cmd_root.go) and [run.go](https://github.com/Delfimarime/sauron/blob/main/cli/internal/service/execution/run.go).
{% </deep> %}
