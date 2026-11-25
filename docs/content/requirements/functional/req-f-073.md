+++
title = "A plugin that refuses its settings fails the run"
description = "If a plugin refuses its settings, then the CLI shall fail `sauron run` before any scenario runs, reporting the rejected settings by key."
weight = 73

[extra]
kind = "requirement"
audience = ["product-owner", "plugin-author", "developer"]
level = "detail"
id = "REQ-F-073"
area = "plugins"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/integration/plugin/launcher_test.go: TestLauncherThenConfigure",
  "plugin-sdk/extension/server_test.go: TestGrpcServerConfigure",
  "cli/internal/usecase/fx_test.go: TestNewRunFxOptionsConfiguresThePlugins",
]
+++

A wrong plugin setting is found at the start, not halfway through a run. The plugins after the first one that refuses are not configured.

## Acceptance

- Given a plugin that requires a `url` setting and gets none, when `sauron run` starts, then it fails naming `url`.

## Verification

`TestLauncherThenConfigure`, `TestGrpcServerConfigure` and `TestNewRunFxOptionsConfiguresThePlugins` check it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Plugins](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#plugins-internalintegrationplugin) and the SDK README under [Protocol](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#protocol).
{% </deep> %}
