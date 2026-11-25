+++
title = "Custom placeholder types from the configuration"
description = "The CLI shall accept custom placeholder types under `types`, each a JSON Schema subset of `string`, `integer`, `number` or `boolean`, refusing one with no definition or a keyword its type does not take."
weight = 78

[extra]
kind = "requirement"
audience = ["product-owner", "plugin-author", "developer"]
level = "detail"
id = "REQ-F-078"
area = "plugins"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/app/config/custom_type_test.go: TestConfigurationValidateTypes",
  "cli/internal/app/config/custom_type_test.go: TestTypeChecker",
]
+++

You give plugin sentences words of your domain, such as an `environment` that is one of `dev`, `staging` and `prod`, and Sauron checks them. Plugins never define types; the configuration does.

## Acceptance

- Given a type of `type: object`, when a command loads the configuration, then it fails.

## Verification

`TestConfigurationValidateTypes` and `TestTypeChecker` check it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration) and the SDK README under [Custom placeholders](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#custom-placeholders).
{% </deep> %}
