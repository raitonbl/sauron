+++
title = "Extend with plugins"
description = "Where the configuration declares a plugin, Sauron adds the plugin's sentences to the vocabulary, calls the plugin when a step matches one, and configures it for a run only once its settings pass the schema it declares."
weight = 5
slug = "extend-with-plugins"

[extra]
kind = "feature"
audience = ["product-manager", "product-owner", "operator", "plugin-author"]
level = "detail"
id = "FEAT-05"
acceptance = ["REQ-F-007.1", "REQ-F-007.3", "REQ-F-007.4", "REQ-F-007.5", "REQ-F-007.6"]

[taxonomies]
requirements = ["REQ-F-007", "NFR-PRF-001", "NFR-MNT-001"]
elements = ["ctr.plugin", "cmp.host.registry", "cmp.host.launcher", "cmp.host.client", "cmp.int.catalog", "cmp.sdk.extension", "cmp.sdk.protocol", "cmp.sdk.api"]
+++

**As a** plugin author, **I want** to add sentences to Sauron's language with a binary I build with the plugin SDK, **so that** a scenario can check an external system that a CI workflow acted on.

The operator declares the plugin in the configuration, with the settings it takes:

```yaml
apiVersion: sauron.delfimarime.github.io/v1alpha1
kind: Configuration
spec:
  plugins:
    greeter:
      file: greeter
      settings:
        salutation: Good morning
```

A scenario then uses the plugin's sentence, which checks that a greeting starts with the configured salutation:

```gherkin
Feature: Greetings

  Scenario: A greeting is polite
    Then the greeting "Good morning, Ada" should be polite
```

The plugin is the SDK README's [A minimal plugin](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#a-minimal-plugin): one sentence and one required setting, `salutation`.

{% <takeaways> %}
- A plugin is a binary you declare by name in the configuration; its sentences join the vocabulary.
- Its settings are checked against the schema it declares, before any scenario runs.
- A plugin checks; it does not act.
{% </takeaways> %}

## Behaviour

**A plugin is declared by name.** `plugins.<name>` in the configuration holds the plugin's `file`, absolute or relative to `<home>/plugin/`, and its optional `settings`. The file must exist and be executable, or every command that launches the plugins fails, naming the plugin. The environment cannot declare a plugin.

**Its sentences join the vocabulary.** `run`, `validate` and `vocabulary` launch every declared plugin and read its sentences, each with the description and the example the plugin gives it. A plugin's sentence is listed with the keyword `Then` and the plugin's name as its source ({{ <ref id="REQ-F-007.1" /> }}). `version` launches none.

**A matching step calls the plugin.** The step's values are checked against the types of their placeholders, dynamic values filled first, and the plugin receives each as that type, with a snapshot of the scenario's values, its files by path and, when recorded, its Git ref and workflow run. An error the plugin returns fails the step. The plugin changes the scenario only through its response, values then files, which Sauron applies before the step ends, so a later step reads what an earlier one set ({{ <ref id="REQ-F-007.3" /> }}).

**A sentence may use a custom type.** The configuration defines it under `types`, such as `{environment}`, and the plugin receives the base value: a string, an integer, a number or a boolean. A sentence that names a type the configuration does not define fails every command that launches the plugins. A value the type refuses fails the step, naming the placeholder.

**A plugin declares its settings.** Its schema gives each setting a type (string, number, bool, list of strings or object), says whether it is required and whether it is sensitive, and is the same whatever the settings. `run` and `validate` check the settings against it once every plugin has launched. Every failure is reported and the start fails before any feature file is read, naming the plugin and the path and never a value: `plugin "vault": settings: auth.tokn: unknown attribute` ({{ <ref id="REQ-F-007.4" /> }}).

**A setting can come from the environment.** `SAURON_PLUGIN_<NAME>_<PATH>`, the plugin's name and the setting's dotted path in upper case with every character outside `A-Z0-9` read as `_`, sets a string, a number or a bool, and wins over the configuration: `SAURON_PLUGIN_VAULT_AUTH_TOKEN` gives the plugin `vault` its setting `auth.token` ({{ <ref id="REQ-F-007.5" /> }}). A list is set only in the configuration. A sensitive setting comes only from its variable, and its value is masked in every output.

**A plugin can still refuse a setting.** `run` configures each plugin with its checked settings, in name order, before any scenario. A plugin that refuses one fails the run at once with its diagnostic, naming the plugin ({{ <ref id="REQ-F-007.6" /> }}), and the plugins after it are not configured. `validate` configures none and `vocabulary` checks no setting.

**Plugins start together.** They launch concurrently, at most `execution.concurrency` at once, and are listed in name order whatever order they finish in ({{ <ref id="NFR-PRF-001.1" /> }}). A plugin gets none of Sauron's environment: a value reaches it only as a setting.

**Both sides keep one contract.** Sauron and a plugin agree on a versioned protocol, and a host of another version is refused at the handshake. The SDK's CI fails when the generated gRPC code differs from the protobuf contracts it comes from ({{ <ref id="NFR-MNT-001.1" /> }}).

{% <deep title="Exact rules: keys, variables and diagnostics"> %}
The source of truth is the READMEs:

- [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration): `plugins`, the schema, what each command does, the check, the types and the variables, and `types`.
- [The language](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-language): custom placeholders.
- [Plugins](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#plugins-internalintegrationplugin): how Sauron launches, checks and configures them.
- [Settings schema](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#settings-schema), [Describing a sentence](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#describing-a-sentence) and [Protocol](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#protocol): what a plugin author declares and what the two sides agree on.
{% </deep> %}

{% <deep title="For engineers: where plugins live"> %}
The {{ <ref id="cmp.host.registry" /> }} launches the plugins, checks their settings and configures them; the {{ <ref id="cmp.host.launcher" /> }} starts each binary and the {{ <ref id="cmp.host.client" /> }} calls it. The {{ <ref id="cmp.int.catalog" /> }} reads the plugins' sentences with the rest. In the {{ <ref id="ctr.plugin" /> }}, {{ <ref id="cmp.sdk.extension" /> }} serves the operations, {{ <ref id="cmp.sdk.protocol" /> }} is what both sides agree on and {{ <ref id="cmp.sdk.api" /> }} holds the protobuf contract. The CLI's side is [Hosting plugins](@/architecture/containers/sauron-cli/hosting-plugins.md), the plugin's [Serving a plugin call](@/architecture/containers/sauron-plugin/serving-a-plugin-call.md), and the plugin itself [Sauron plugin](@/architecture/containers/sauron-plugin.md). Plugins running out of process over gRPC are {{ <ref id="ADR-0004" /> }}, the settings schema and the rule that only a run configures a plugin are {{ <ref id="ADR-0005" /> }}, and custom types coming only from the configuration are {{ <ref id="ADR-0019" /> }}.
{% </deep> %}
