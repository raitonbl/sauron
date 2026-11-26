+++
title = "Configure once: file, environment, flags"
description = "The CLI shall read its settings from one configuration file, a `SAURON_` environment variable overriding a key and `--set key=value` overriding both, and refuse an unknown key or a mistyped value by its path."
weight = 13

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-013"
area = "configuration"
priority = "must"

[[extra.criteria]]
id = "REQ-F-013.1"
given = "a file with `execution.scenario_timeout: 45m` and `SAURON_EXECUTION_SCENARIO_TIMEOUT=1h`"
when = "a command loads the configuration"
then = "the timeout is one hour"

[[extra.criteria]]
id = "REQ-F-013.2"
given = "`SAURON_EXECUTION_SCENARIO_TIMEOUT=1h` and `--set execution.scenario_timeout=2h`"
when = "a command loads the configuration"
then = "the timeout is two hours"

[[extra.criteria]]
id = "REQ-F-013.3"
given = "`concurrency: \"2\"` under `execution` in the file"
when = "a command loads it"
then = "it fails naming `execution.concurrency` and the expected type"

[[extra.criteria]]
id = "REQ-F-013.4"
given = "`--set execution.timeout=1m`"
when = "a command loads the configuration"
then = "it fails naming the unknown key `execution.timeout`"

[[extra.criteria]]
id = "REQ-F-013.5"
given = "a configuration whose repository has no token"
when = "`sauron run` starts"
then = "it fails with an error naming the three ways to set the token"
+++

The configuration, never the scenario, says where and how; that is what lets one feature file serve several engines and keeps secrets out of files.

{% <deep title="Source"> %}
The exact values are in the CLI README, under [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration).
{% </deep> %}
