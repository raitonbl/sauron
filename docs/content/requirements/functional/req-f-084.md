+++
title = "Scalar plugin settings from the environment"
description = "Where a `SAURON_PLUGIN_<NAME>_<PATH>` variable names a string, number or bool setting of a declared plugin, the CLI shall use its value, parsed to the declared type, over the configuration's."
weight = 84

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "plugin-author", "developer"]
level = "detail"
id = "REQ-F-084"
area = "plugins"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/integration/plugin/settings_environment_test.go: TestVariablePrefix",
  "cli/internal/integration/plugin/settings_environment_test.go: TestIndexEnvironment",
  "cli/internal/integration/plugin/settings_test.go: TestPluginSettingsResolve",
  "cli/internal/app/config/load_test.go: TestLoad",
  "cli/internal/usecase/fx_test.go: TestNewRunFxOptionsConfiguresThePlugins",
]
+++

A setting, a secret above all, can stay out of the configuration file. The variable is the plugin's name and the setting's dotted path, in upper case, with every character outside `A-Z0-9` read as `_`. It sets a setting at any depth, whether the file has the key or not, and creates the objects above it. A list is set only in the configuration, and text that does not parse to the declared type is refused, naming the variable and never its value.

## Acceptance

- Given `SAURON_PLUGIN_VAULT_AUTH_TOKEN`, when `sauron run` starts, then the plugin `vault` receives its value as `auth.token`.
- Given `SAURON_PLUGIN_VAULT_HOSTS` for a list, when `sauron run` starts, then it fails with `plugin "vault": settings: SAURON_PLUGIN_VAULT_HOSTS: hosts is a list: set it in the configuration file`.

## Verification

The tests named under "Verified by" cover the variable's name, its parsing, and its value laid over the configuration's, up to a real plugin process.

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration), at `plugins`.
{% </deep> %}
