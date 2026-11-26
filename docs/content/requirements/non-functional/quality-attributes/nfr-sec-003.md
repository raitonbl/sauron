+++
title = "Plugins, programs and containers get none of Sauron's secrets"
description = "The CLI shall give a plugin and a container none of its environment, and a program only the allowlisted variables and those `execution.commands.environment` lists."
weight = 3

[extra]
kind = "requirement"
audience = ["product-owner", "security", "developer"]
level = "detail"
id = "NFR-SEC-003"
area = "isolation"
priority = "must"

[[extra.criteria]]
id = "NFR-SEC-003.1"
given = "`SAURON_REPOSITORY_TOKEN` in Sauron's environment"
when = "a plugin starts"
then = "the variable is not in the plugin's environment"

[[extra.criteria]]
id = "NFR-SEC-003.2"
given = "a program a scenario runs"
when = "it starts"
then = "it sees `PATH`, `HOME`, `TMPDIR`, `LANG`, `LC_ALL` and the variables `execution.commands.environment` lists, and no variable that starts with `SAURON_`"

[[extra.criteria]]
id = "NFR-SEC-003.3"
given = "a container a scenario runs or starts"
when = "it starts"
then = "it has none of the host's environment"
+++

Operating safely: a scenario runs code Sauron did not write (a plugin, the pipeline's own build) beside the tokens Sauron holds.

{% <deep title="Source"> %}
The exact values are in the CLI README, under [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration) and [The language](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-language).
{% </deep> %}
