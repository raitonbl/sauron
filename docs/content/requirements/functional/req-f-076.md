+++
title = "A matching step calls the plugin"
description = "When a step matches a plugin sentence, the CLI shall call the plugin's operation with the step's typed values, a snapshot of the scenario's values, its files, and the Git ref and workflow when recorded."
weight = 76

[extra]
kind = "requirement"
audience = ["product-owner", "plugin-author", "developer"]
level = "detail"
id = "REQ-F-076"
area = "plugins"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/integration/plugin/registry_test.go: TestGrpcRegistryDefinitionsBind",
  "cli/internal/integration/plugin/registry_test.go: TestGrpcRegistryDefinitionsSendTypedValues",
]
+++

A plugin works with what the scenario has learnt so far, such as the branch it pushed or the workflow run it started, and receives values already converted to their types.

## Acceptance

- Given a plugin sentence with a typed placeholder, when a step matches it, then the operation receives the value as that type, not as text.

## Verification

`TestGrpcRegistryDefinitionsBind` and `TestGrpcRegistryDefinitionsSendTypedValues` check it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Plugins](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#plugins-internalintegrationplugin).
{% </deep> %}
