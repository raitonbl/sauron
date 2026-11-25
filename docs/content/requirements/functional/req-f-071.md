+++
title = "Plugin sentences read before any settings"
description = "When `run`, `validate` or `vocabulary` starts, the CLI shall launch every declared plugin as a process of its own and read its sentences before sending it any settings."
weight = 71

[extra]
kind = "requirement"
audience = ["product-owner", "plugin-author", "developer"]
level = "detail"
id = "REQ-F-071"
area = "plugins"
priority = "unset"
status = "implemented"
+++

Validating and listing the vocabulary use a plugin's sentences without ever handing it its settings, which the report treats as possibly secret. The plugin binaries must therefore be present for those commands too.

## Acceptance

- Given a declared plugin, when you run `sauron vocabulary`, then its sentences are listed and it has received no settings.

## Verification

No named test proves the whole of it, so its status is implemented. `TestLauncherThenConfigure` shows that the sentences are read before any settings are sent, `TestWithConfigure` that only a graph built to configure sends settings, and `TestNewValidateFxOptionsStartsThePlugins` that `validate` starts a plugin without configuring it; no test starts a plugin under `vocabulary`.

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Plugins](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#plugins-internalintegrationplugin) and the SDK README under [Protocol](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#protocol).
{% </deep> %}
