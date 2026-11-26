+++
title = "Plugin sentences read before any settings"
description = "When `run`, `validate` or `vocabulary` starts, the CLI shall launch every declared plugin as a process of its own and read its sentences and the schema of its settings before sending it any settings."
weight = 71

[extra]
kind = "requirement"
audience = ["product-owner", "plugin-author", "developer"]
level = "detail"
id = "REQ-F-071"
area = "plugins"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/usecase/fx_test.go: TestNewVocabularyFxOptionsStartsThePlugins",
  "cli/internal/usecase/fx_test.go: TestNewValidateFxOptionsStartsThePlugins",
  "cli/internal/integration/plugin/fx_test.go: TestWithConfigure",
  "cli/internal/integration/plugin/extension_client_test.go: TestExtensionClientCapabilities",
]
+++

Validating and listing the vocabulary use a plugin's sentences without ever handing it its settings. Only `run` configures a plugin; `vocabulary` does not even check its settings. The plugin binaries must therefore be present for those commands too.

## Acceptance

- Given a declared plugin with a setting it refuses and a setting its schema does not declare, when you run `sauron vocabulary`, then its sentences are listed and it has received no settings.

## Verification

`TestNewVocabularyFxOptionsStartsThePlugins` starts a real plugin under `vocabulary` with a setting it refuses when configured, then with one its schema does not declare; the plugin's sentence is listed both times. The other tests show that `validate` configures no plugin, that only a graph built to configure sends settings, and that the sentences and the schema are read before `Configure`. The files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Plugins](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#plugins-internalintegrationplugin) and the SDK README under [Protocol](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#protocol).
{% </deep> %}
