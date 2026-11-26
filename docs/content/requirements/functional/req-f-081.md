+++
title = "A plugin declares the schema of its settings"
description = "The SDK shall send the schema of a plugin's settings, which the plugin's factory declares, with the plugin's sentences in the answer to `Capabilities`, before any settings."
weight = 81

[extra]
kind = "requirement"
audience = ["product-owner", "plugin-author", "developer"]
level = "detail"
id = "REQ-F-081"
area = "plugins"
priority = "unset"
status = "verified"
verified_by = [
  "plugin-sdk/extension/server_test.go: TestGrpcServerCapabilities",
  "plugin-sdk/extension/server_test.go: TestNewGRPCPlugin",
  "plugin-sdk/internal/wire/schema_test.go: TestCheckSchema",
  "plugin-sdk/protocol/codec_test.go: TestDecodeSchema",
  "cli/internal/integration/plugin/extension_client_test.go: TestExtensionClientCapabilitiesRefusesASchema",
]
+++

A plugin states every setting it takes: its type (a string, a number, a bool, a list of strings or an object of further settings), whether it is required and whether it is sensitive. Sauron checks the settings against it before it sends them. A schema that breaks the SDK's rules is refused when the plugin starts, and by the CLI from a plugin written without the SDK.

## Acceptance

- Given a plugin, when Sauron calls `Capabilities`, then the answer holds the plugin's sentences and the schema of its settings, before `Configure`.
- Given a schema that marks a list of strings `hosts` sensitive, when the plugin starts, then it fails with `schema: attribute "hosts": a list of strings cannot be sensitive`.

## Verification

The tests named under "Verified by" cover the schema in the `Capabilities` answer, its rules at the plugin's start, and the CLI's refusal of a schema that breaks them.

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the SDK README under [Settings schema](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#settings-schema) and [Protocol](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#protocol).
{% </deep> %}
