+++
title = "A plugin gets none of Sauron's environment"
description = "The CLI shall start a plugin with none of its own environment, its `SAURON_` and `OTEL_*` variables included."
weight = 9

[extra]
kind = "requirement"
audience = ["product-owner", "security", "developer"]
level = "detail"
id = "NFR-SEC-009"
area = "isolation"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/integration/plugin/launcher_test.go: TestLauncherThenConfigure",
]
+++

A plugin cannot read the repository's token or any other credential from Sauron's environment; it works only with the `settings` you give it.

## Acceptance

- Given `SAURON_REPOSITORY_TOKEN` in Sauron's environment, when a plugin starts, then the variable is not in the plugin's environment.

## Verification

`TestLauncherThenConfigure` checks it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Telemetry](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#telemetry) and [Plugins](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#plugins-internalintegrationplugin).
{% </deep> %}
