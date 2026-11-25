+++
title = "Custom values checked before the plugin is called"
description = "When a plugin sentence names a custom type, the CLI shall check the step's value against it after filling dynamic values, and pass the plugin only the base value."
weight = 79

[extra]
kind = "requirement"
audience = ["product-owner", "plugin-author", "developer"]
level = "detail"
id = "REQ-F-079"
area = "plugins"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/integration/runtime/parameter_types_test.go: TestNewTypesCustom",
  "cli/internal/integration/plugin/registry_test.go: TestGrpcRegistryDefinitionsFailAValueThatDoesNotConvert",
]
+++

A plugin never sees a value its type refuses: the step fails first, naming the placeholder. The plugin receives a string, an int64, a float64 or a bool.

## Acceptance

- Given a type `replicas` with a maximum of 5, when a step writes 9 for it, then the step fails with `{replicas} "9": greater than 5` and the plugin is not called.

## Verification

`TestNewTypesCustom` and `TestGrpcRegistryDefinitionsFailAValueThatDoesNotConvert` check it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [The language](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-language) and the SDK README under [Custom placeholders](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#custom-placeholders).
{% </deep> %}
