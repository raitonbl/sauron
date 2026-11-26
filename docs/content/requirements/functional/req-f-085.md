+++
title = "Colliding and unmatched plugin variables refused"
description = "If two plugin settings read one `SAURON_PLUGIN_*` variable, or a set one names no setting of a declared plugin, when `sauron run` or `sauron validate` starts, then the CLI shall fail the start, naming the variable and never its value."
weight = 85

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "plugin-author", "developer"]
level = "detail"
id = "REQ-F-085"
area = "plugins"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/integration/plugin/settings_environment_test.go: TestIndexEnvironment",
  "cli/internal/integration/plugin/registry_test.go: TestGrpcRegistryStartReportsASetSharedVariableOnce",
  "cli/internal/usecase/fx_test.go: TestNewValidateFxOptionsStartsThePlugins",
]
+++

A variable never sets a setting by chance. Two settings that read one variable fail `run` and `validate`, set or not, naming both, and a set one is used by neither. A variable left over from a removed plugin, or one with a typo, fails the start until it is unset, instead of being ignored. Within one plugin's schema, two settings that read one variable are already refused by the SDK, and by the CLI when it reads the plugin's schema, so that plugin fails the launch in every command. `sauron vocabulary` checks no setting otherwise: a variable two plugins share, or one that names no setting, fails nothing there.

## Acceptance

- Given the plugins `vault`, with `auth.token`, and `vault_auth`, with `token`, when `sauron validate` starts, then it fails with `SAURON_PLUGIN_VAULT_AUTH_TOKEN names plugin "vault" attribute auth.token and plugin "vault_auth" attribute token`.
- Given `SAURON_PLUGIN_GONE_TOKEN` set and no plugin `gone`, when `sauron run` starts, then it fails with `SAURON_PLUGIN_GONE_TOKEN: names no setting of a configured plugin`.

## Verification

The tests named under "Verified by" cover collisions across plugins and within one, a variable that names no setting, and a set shared variable reported once.

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration), at `plugins`.
{% </deep> %}
