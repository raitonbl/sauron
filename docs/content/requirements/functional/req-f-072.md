+++
title = "Plugins configured only to run scenarios"
description = "When `sauron run` starts, the CLI shall configure each launched plugin with its resolved settings, in name order, once all have launched and their settings are checked, and before any scenario runs."
weight = 72

[extra]
kind = "requirement"
audience = ["product-owner", "plugin-author", "developer"]
level = "detail"
id = "REQ-F-072"
area = "plugins"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/usecase/fx_test.go: TestNewRunFxOptionsConfiguresThePlugins",
  "cli/internal/integration/plugin/registry_test.go: TestGrpcRegistryStartResolvesSettings",
]
+++

A plugin receives its settings once, and only when scenarios will run. They are its resolved settings: the configuration's, checked against its schema, with the values of its `SAURON_PLUGIN_<NAME>_<PATH>` variables laid over them. Until it is configured, its operations answer that it is not.

## Acceptance

- Given two declared plugins, when `sauron run` starts, then each is configured with its own resolved settings before the first scenario runs.

## Verification

`TestNewRunFxOptionsConfiguresThePlugins` and `TestGrpcRegistryStartResolvesSettings` check it, the second with the environment's value sent over the configuration's; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration) and the SDK README under [Protocol](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#protocol).
{% </deep> %}
