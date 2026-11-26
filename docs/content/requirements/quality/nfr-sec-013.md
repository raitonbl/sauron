+++
title = "A sensitive plugin setting refused in the configuration"
description = "If a sensitive plugin setting is given in the configuration when `sauron run` or `sauron validate` starts, then the CLI shall fail the start with a diagnostic that names the variable to set instead and never holds the value."
weight = 13

[extra]
kind = "requirement"
audience = ["product-owner", "security", "operator", "plugin-author", "developer"]
level = "detail"
id = "NFR-SEC-013"
area = "secrets"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/integration/plugin/settings_test.go: TestPluginSettingsResolve",
  "cli/internal/integration/plugin/registry_test.go: TestGrpcRegistryStartResolvesSettings",
  "cli/internal/usecase/fx_test.go: TestNewRunFxOptionsConfiguresThePlugins",
]
+++

A secret a plugin declares sensitive comes only from its `SAURON_PLUGIN_<NAME>_<PATH>` variable, never from a file that is shared or committed. The configuration is one map, so the value is refused whether it came from the file, `--set` or `SAURON_PLUGINS_<NAME>_SETTINGS_<KEY>`. A refused value is still added to the command's mask before the diagnostic is printed. `sauron vocabulary` checks no setting, so there such a value is neither refused nor added to the mask.

## Acceptance

- Given `auth.token`, a sensitive setting of the plugin `vault`, under `plugins.vault.settings` in the file, when `sauron run` or `sauron validate` starts, then it fails with `plugin "vault": settings: auth.token: is sensitive: set SAURON_PLUGIN_VAULT_AUTH_TOKEN`.

## Verification

The tests named under "Verified by" cover the refusal, its message, and the refused value masked, through a real plugin process too.

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration), at `plugins`.
{% </deep> %}
