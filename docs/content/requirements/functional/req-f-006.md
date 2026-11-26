+++
title = "Check with programs and containers"
description = "The CLI shall offer sentences that run a scenario's file, a jar or a container and assert the exit code, the output and the error output of the last one run."
weight = 6

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-006"
area = "programs"
priority = "should"

[[extra.criteria]]
id = "REQ-F-006.1"
given = "a script that exits with 3"
when = "the scenario runs it and then checks the exit code 3"
then = "both steps pass"

[[extra.criteria]]
id = "REQ-F-006.2"
given = "a script the scenario downloaded as `cli`"
when = "the step `file \"cli\" is run` runs it"
then = "it runs in a new folder with stdin closed"

[[extra.criteria]]
id = "REQ-F-006.3"
given = "a scenario that started a container"
when = "it ends, passed or failed"
then = "the container is removed"
+++

Some behaviour shows only when what the pipeline built is run: the scenario runs it and asserts the result, in the same language.

{% <deep title="Source"> %}
The exact values are in the CLI README, under [The language](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-language) and [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration).
{% </deep> %}
