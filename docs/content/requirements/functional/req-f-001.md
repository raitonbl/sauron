+++
title = "Describe CI behaviour in a closed vocabulary"
description = "The CLI shall bind every step of a scenario to one sentence of its closed vocabulary and check each value against its placeholder's type before the step acts."
weight = 1

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-001"
area = "language"
priority = "must"

[[extra.criteria]]
id = "REQ-F-001.1"
given = "a step that no sentence matches"
when = "`sauron run` ends"
then = "the scenario's status is `Undefined`, its error says the step is not implemented and the command fails"

[[extra.criteria]]
id = "REQ-F-001.2"
given = "a step that writes a status Sauron does not know"
when = "the step runs"
then = "it fails before it acts, naming `{status}` and the unknown status"

[[extra.criteria]]
id = "REQ-F-001.3"
given = "`--parameter base=https://example.test`"
when = "a step reads `.Parameters.base`"
then = "it gets that URL"

[[extra.criteria]]
id = "REQ-F-001.4"
given = "a step that reads a parameter or a value the scenario does not have"
when = "the step runs"
then = "it fails naming the missing value"
+++

This is the "single language": what a scenario may say is fixed, typed and the same whatever the provider; nobody writes step code.

{% <deep title="Source"> %}
The exact values are in the CLI README, under [The language](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-language) and [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration).
{% </deep> %}
