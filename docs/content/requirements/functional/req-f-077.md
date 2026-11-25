+++
title = "Plugin changes applied, then its error"
description = "When a plugin operation returns, the CLI shall apply its value changes, then its file changes, each in order, and then fail the step if the operation returned an error."
weight = 77

[extra]
kind = "requirement"
audience = ["product-owner", "plugin-author", "developer"]
level = "detail"
id = "REQ-F-077"
area = "plugins"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/integration/plugin/registry_test.go: TestGrpcRegistryDefinitionsBind",
  "cli/internal/integration/plugin/extension_client_test.go: TestExtensionClientExecute",
]
+++

A plugin saves values and files for later steps only through its response, and a check that does not hold fails your scenario like one of Sauron's own sentences. A file it names outside the scenario's folder fails the step.

## Acceptance

- Given an operation that sets a value and a file, when its step ends, then a later step reads both.
- Given an operation that returns an error, when its step runs, then the step fails with that error.

## Verification

`TestGrpcRegistryDefinitionsBind` and `TestExtensionClientExecute` check it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Plugins](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#plugins-internalintegrationplugin) and the SDK README under [Packages](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#packages).
{% </deep> %}
