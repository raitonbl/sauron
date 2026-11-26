+++
title = "validate checks plugin settings without credentials"
description = "When `sauron validate` starts, the CLI shall check each plugin's settings as `run` does, except that a required sensitive setting may be absent."
weight = 83

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "plugin-author", "developer"]
level = "detail"
id = "REQ-F-083"
area = "plugins"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/usecase/fx_test.go: TestNewValidateFxOptionsStartsThePlugins",
  "cli/internal/integration/plugin/registry_test.go: TestGrpcRegistryStartResolvesSettings",
  "cli/internal/integration/plugin/fx_test.go: TestWithoutSettings",
  "cli/internal/usecase/fx_test.go: TestNewVocabularyFxOptionsStartsThePlugins",
]
+++

You can check feature files and the plugins' settings before a run without the secrets that only the run needs. `validate` configures no plugin, so a required sensitive setting, a required object's included, may be absent there; every other check is the same as in `run`. `sauron vocabulary` checks no setting at all: the configuration still collects the `SAURON_PLUGIN_*` variables, as for every command, but no plugin setting is resolved from them and nothing is added to the mask.

## Acceptance

- Given a plugin `vault` whose settings hold `auth.url` but not `auth.token`, a required sensitive setting of `auth`, when you run `sauron validate`, then the settings pass, and `sauron run` fails with `plugin "vault": settings: auth.token: is required`.

## Verification

The tests named under "Verified by" cover `validate` without the sensitive setting, the same check when the plugins are configured, and the `vocabulary` graph, which checks nothing.

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Commands and flags](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#commands-and-flags) and [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration), at `plugins`.
{% </deep> %}
