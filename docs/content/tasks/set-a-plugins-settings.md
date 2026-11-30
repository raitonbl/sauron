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
         file: vault.plugin
         settings:
           url: https://vault.local
           retries: 3
           hosts: [a.local, b.local]
   ```

   What `file` and `settings` take is under [plugins](@/reference/configuration.md#plugins).

## Set a setting from a variable

1. Set a string, number or bool setting with its `SAURON_PLUGIN_<NAME>_<PATH>` variable. **Variables** under [plugins](@/reference/configuration.md#plugins) says how the variable's name is formed and which value wins over the file.

## Set a sensitive setting

1. Set a sensitive setting with its variable, and nowhere else: see **Sensitive** under [plugins](@/reference/configuration.md#plugins).

[What is masked](@/reference/telemetry.md#what-is-masked) says how Sauron keeps its value out of its outputs.

## Check the settings

1. Run `sauron validate` with your configuration on a feature file or a collection.
2. Correct each setting it reports, as [What the check says](@/reference/configuration.md#what-the-check-says) explains.

## What's next

- [plugins](@/reference/configuration.md#plugins), for every rule of a plugin's declaration and settings
- [Settings schema](@/reference/plugin-contract.md#settings-schema), for how a plugin declares its settings
