+++
title = "Plugin log lines beside Sauron's own"
description = "The CLI shall write a plugin's log lines with its own, at `log.level` and masked, and in a run into the `logs.jsonl` of the scenario whose trace they carry."
weight = 102

[extra]
kind = "requirement"
audience = ["operator", "developer"]
level = "detail"
id = "NFR-OBS-002"
area = "logs"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/integration/plugin/launcher_test.go: TestLauncherPluginLogsCarryTheTrace",
  "cli/internal/integration/plugin/logger_test.go: TestPluginStderrReachesAnInterceptSink",
]
+++

You read a plugin's lines where the scenario that called it is, with the plugin's name on each. A line with no trace id goes to the run's file, and a plugin's write to its standard error outside its logger is lost.

## Acceptance

- Given a plugin operation that logs while a scenario runs, when the run ends, then the line is in that scenario's `logs.jsonl`.

## Verification

`TestLauncherPluginLogsCarryTheTrace` and `TestPluginStderrReachesAnInterceptSink` check it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Telemetry](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#telemetry) and [Plugins](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#plugins-internalintegrationplugin).
{% </deep> %}
