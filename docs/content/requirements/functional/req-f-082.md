+++
title = "Plugin settings checked against the plugin's schema"
description = "When `run` or `validate` starts, the CLI shall check each plugin's settings against the plugin's schema, text parsed to the declared type, and fail the start with every diagnostic, naming plugin and path, never a value."
weight = 82

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "plugin-author", "developer"]
level = "detail"
id = "REQ-F-082"
area = "plugins"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/integration/plugin/settings_test.go: TestPluginSettingsResolve",
  "cli/internal/integration/plugin/registry_test.go: TestGrpcRegistryStartResolvesSettings",
  "cli/internal/usecase/fx_test.go: TestNewRunFxOptionsConfiguresThePlugins",
  "cli/internal/usecase/fx_test.go: TestNewValidateFxOptionsStartsThePlugins",
]
+++

A misspelt or mistyped setting fails the start, before any feature file is read, instead of reaching the plugin. A key the schema does not declare, at any depth, a value of another type and a required setting left absent are each reported; a required setting is checked only when the object holding it is present, or is itself required. Text from the file, `--set` or the environment is parsed to the declared number or bool; a list or an object is never parsed from text. A diagnostic names paths, types and variables only, so a secret under a mistyped key is never printed.

## Acceptance

- Given `retries: "3"` for a number setting, when `sauron run` starts, then the plugin receives the number 3.
- Given `auth.tokn`, a key the schema does not declare, when `sauron validate` starts, then it fails with `plugin "vault": settings: auth.tokn: unknown attribute`.

## Verification

The tests named under "Verified by" cover each diagnostic, the parsing of text, the order of the diagnostics and the settings that reach a real plugin process.

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration), at `plugins`.
{% </deep> %}
