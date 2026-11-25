+++
title = "An undefined type stops the plugins"
description = "If a plugin sentence names a type the configuration does not define, or a parameter type the CLI cannot capture, then the CLI shall fail every command that launches plugins, naming the plugin and the sentence."
weight = 80

[extra]
kind = "requirement"
audience = ["product-owner", "plugin-author", "developer"]
level = "detail"
id = "REQ-F-080"
area = "plugins"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/integration/plugin/registry_test.go: TestGrpcRegistryCustomTypes",
  "cli/internal/integration/catalog_test.go: TestCatalogLoadRefuses",
]
+++

A plugin and a configuration that do not match are caught when the plugins launch, by `sauron validate` too, before any scenario runs.

## Acceptance

- Given a plugin sentence with `{environment}` and no `environment` type in the configuration, when `sauron validate` starts, then it fails naming the plugin and the sentence.

## Verification

`TestGrpcRegistryCustomTypes` and `TestCatalogLoadRefuses` check it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [The language](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-language) and the SDK README under [Custom placeholders](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#custom-placeholders).
{% </deep> %}
