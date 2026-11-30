+++
title = "Set a plugin's settings"
description = "Give a declared plugin the settings its schema takes: in the configuration file, from a variable, and a sensitive setting from its variable only, then check them."
weight = 40

[extra]
kind = "task"
audience = ["operator"]
+++


A plugin takes the settings its schema declares, such as the address of the service it calls. You give them in the configuration file or in variables.

## Before you begin

- A configuration file: see [Configuration](@/reference/configuration.md#configuration).
- The plugin's binary, and the settings its schema declares: see [Settings schema](@/reference/plugin-contract.md#settings-schema).

## Declare the plugin and its settings

1. In the configuration, declare the plugin under `plugins` and give its settings:

   ```yaml
   apiVersion: sauron.raitonbl.github.io/v1alpha1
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

## Set a setting from a variable

1. Set a string, a number or a bool setting with `SAURON_PLUGIN_<NAME>_<PATH>`: the plugin's name and the setting's dotted path in upper case, so `vault`'s `auth.token` is `SAURON_PLUGIN_VAULT_AUTH_TOKEN`.

The variable wins over the file. A list is set only in the configuration.

## Set a sensitive setting

1. Set a sensitive setting only with its variable: a sensitive setting is the exception to the file, and one found in the configuration is refused.

Sauron adds every sensitive value it meets to its mask, so it reads `***` in its outputs.

## Check the settings

1. Run `sauron validate` with your configuration on a feature file or a collection.
2. Correct each setting it reports, as [What the check says](@/reference/configuration.md#what-the-check-says) explains.

## What's next

- [plugins](@/reference/configuration.md#plugins), for every rule of a plugin's declaration and settings
- [Settings schema](@/reference/plugin-contract.md#settings-schema), for how a plugin declares its settings
