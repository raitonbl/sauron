+++
title = "Extend the vocabulary with plugins"
description = "Where the configuration declares a plugin, the CLI shall add its sentences to the vocabulary, call its operation when a step matches one, and configure it for a run only once its settings pass the schema it declares."
weight = 7

[extra]
kind = "requirement"
audience = ["product-owner", "plugin-author", "developer"]
level = "detail"
id = "REQ-F-007"
area = "plugins"
priority = "should"

[[extra.criteria]]
id = "REQ-F-007.1"
given = "a plugin `deployer` with one sentence"
when = "you list the vocabulary"
then = "the sentence appears as `Then` with the source `deployer`"

[[extra.criteria]]
id = "REQ-F-007.2"
given = "a plugin sentence with a typed placeholder"
when = "a step matches it"
then = "the operation receives the value as that type, with the scenario's values and files, and its Git ref and workflow when recorded"

[[extra.criteria]]
id = "REQ-F-007.3"
given = "an operation that sets a value and a file"
when = "its step ends"
then = "a later step reads both"

[[extra.criteria]]
id = "REQ-F-007.4"
given = "`auth.tokn`, a key the schema does not declare"
when = "`sauron validate` starts"
then = "it fails with `plugin \"vault\": settings: auth.tokn: unknown attribute`"

[[extra.criteria]]
id = "REQ-F-007.5"
given = "`SAURON_PLUGIN_VAULT_AUTH_TOKEN`"
when = "`sauron run` starts"
then = "the plugin `vault` receives its value as `auth.token`"

[[extra.criteria]]
id = "REQ-F-007.6"
given = "a plugin that refuses a setting its schema allows"
when = "`sauron run` starts"
then = "it fails with the plugin's diagnostic, naming the plugin, before any scenario runs"
+++

No closed vocabulary covers every team's CI; a plugin adds the checks of one domain without opening the language to step code, and a wrong setting stops the run at its start, never halfway through a scenario that already changed the repository.

{% <deep title="Source"> %}
The exact values are in the CLI README, under [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration), [The language](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-language) and [Plugins](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#plugins-internalintegrationplugin), and in the plugin SDK README, under [Settings schema](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#settings-schema) and [Protocol](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#protocol).
{% </deep> %}
