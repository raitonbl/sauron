+++
title = "Settings"
description = "How a plugin declares the settings it takes, which of them are secret, how they are set from the configuration and the environment, and what Sauron checks before it sends them."
weight = 4

[extra]
kind = "narrative"
audience = ["plugin-author", "developer"]
level = "detail"
+++

A plugin declares every setting it takes. Sauron checks the settings an operator gave it against that declaration before it sends them, so most mistakes fail at the start of a command, with a message that names the setting and never its value.

{% <takeaways> %}
- A plugin's `Factory` returns its settings schema, and an empty schema takes no settings.
- A setting marked sensitive is set only from an environment variable, and Sauron masks it.
- `sauron validate` checks the settings against the schema but configures no plugin.
{% </takeaways> %}

## What you need

A plugin with a `Factory`, as in the SDK's minimal plugin. The schema is part of the `Factory`: it is static and the same whatever the settings, so Sauron reads it once, right after the handshake, together with the plugin's sentences.

## Declare the schema

A `Schema` maps each setting's name to its `Attribute`: its type, whether it is required, whether it is sensitive, a description and, for an object, its own attributes.

```go
func (factory) Schema() extension.Schema {
	return extension.Schema{
		"url":     {Type: extension.TypeString, Required: true, Description: "The registry."},
		"retries": {Type: extension.TypeNumber},
		"hosts":   {Type: extension.TypeStringList},
		"auth": {Type: extension.TypeObject, Attributes: extension.Schema{
			"user":  {Type: extension.TypeString, Required: true},
			"token": {Type: extension.TypeString, Required: true, Sensitive: true},
		}},
	}
}
```

A name is `[a-z][a-z0-9_]*`. Required means present, not non-empty: an empty string passes Sauron's check, so refusing it is the job of your `New`, with a `SettingError`. Nothing has a default, and an optional setting that was not given is absent from what `New` receives. If your plugin's schema breaks the rules, `Serve` returns when the plugin starts and Sauron refuses the same schema from a plugin written in another language.

## Let the operator set them

In the configuration, the operator declares the plugin under `plugins` and gives its settings:

```yaml
apiVersion: sauron.delfimarime.github.io/v1alpha1
kind: Configuration
spec:
  plugins:
    vault:
      file: vault.plugin   # absolute, or relative to <home>/plugin/
      settings:            # optional; checked against the plugin's schema
        url: https://vault.local
        retries: 3
        hosts: [a.local, b.local]
```

A string, a number or a bool setting can also come from `SAURON_PLUGIN_<NAME>_<PATH>`: the plugin's name and the setting's dotted path in upper case, so `vault`'s `auth.token` is `SAURON_PLUGIN_VAULT_AUTH_TOKEN`. The variable wins over the file. A list is set only in the configuration.

A sensitive setting is the exception to the file: it comes only from its variable, and one found in the configuration is refused. Sauron adds every sensitive value it meets to its mask, so it reads `***` in its outputs.

## What the check says

Sauron reports every failure at once, before it reads any feature file: the variables' first, then each plugin's settings, by dotted path. A diagnostic names paths, types and variables, such as `auth.tokn: unknown attribute` or `auth.url: is required`.

`run` and `validate` run this check. `run` then configures each plugin with the checked settings; `validate` configures none, so there a required sensitive setting may be absent. `sauron vocabulary` checks no setting and reads no variable.

## What you get

An operator who mistypes a key, gives the wrong type or forgets a required setting learns it from Sauron, at the start, and your `New` only has to refuse what a schema cannot say, such as a URL that does not parse. The reasons for reading the schema before any setting is sent are in {{ <ref id="ADR-0005" /> }}.

{% <deep title="Exact rules"> %}
- [Settings schema](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#settings-schema) in the Plugin SDK README: the types and what `New` receives, what `Serve` refuses and the one-line faults.
- [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration) in the CLI README, `plugins`: the check and its diagnostics, the types parsed from text, the variables and the sensitive settings.
- [Plugins](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#plugins-internalintegrationplugin) in the CLI README: which command launches, checks and configures.
{% </deep> %}
