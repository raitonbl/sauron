+++
title = "Secrets are masked in the report, the logs and the traces"
description = "The CLI shall mask the configuration's credentials and the values of sensitive plugin settings in the report directory, in the log lines and spans on the error output, in a command's error and in `validate`'s lines."
weight = 1

[extra]
kind = "requirement"
audience = ["product-owner", "security", "developer"]
level = "detail"
id = "NFR-SEC-001"
area = "secrets"
priority = "unset"
status = "implemented"
+++

The credentials are known once the configuration loads; a sensitive plugin setting is known when the plugins start, and is added to the command's one mask before any plugin is configured and before any diagnostic is printed. A plugin's other settings are not masked.

## Acceptance

- Given an error or a log line that holds a secret of the configuration, when it is written to the report or to the error output, then `***` stands in the secret's place.
- Given a sensitive plugin setting set by its variable, when a log line, a span or an error holds its value, then `***` stands in its place.

{% <deep title="Source"> %}
The CLI README states the behaviour under [Report directory](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#report-directory) and [Telemetry](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#telemetry).
{% </deep> %}
