+++
title = "Secrets masked in every output"
description = "The CLI shall write `***` in place of each credential of the configuration and each sensitive plugin setting in every output, and write to the report no run parameter and no secret of the configuration."
weight = 1

[extra]
kind = "requirement"
audience = ["product-owner", "security", "developer"]
level = "detail"
id = "NFR-SEC-001"
area = "secrets"
priority = "must"

[[extra.criteria]]
id = "NFR-SEC-001.1"
given = "an error or a log line that holds a secret of the configuration"
when = "it is written to the report or to the error output"
then = "`***` stands in the secret's place"

[[extra.criteria]]
id = "NFR-SEC-001.2"
given = "a sensitive plugin setting set by its variable"
when = "a log line, a span or an error holds its value"
then = "`***` stands in its place"

[[extra.criteria]]
id = "NFR-SEC-001.3"
given = "a run with a parameter"
when = "the run ends"
then = "no report file holds the parameter's name or its value"

[[extra.criteria]]
id = "NFR-SEC-001.4"
given = "a configuration with a token and plugin settings"
when = "the run ends"
then = "no report file holds the token or the settings"
+++

Operating safely: a run holds tokens for the Git host and the engine, and its report and logs are kept and shared.

{% <deep title="Source"> %}
The exact values are in the CLI README, under [Telemetry](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#telemetry) and [Report directory](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#report-directory).
{% </deep> %}
