+++
title = "Environment variables and --set override the file"
description = "The CLI shall let a `SAURON_` environment variable override a key the file or the defaults already have, and `--set key=value` override a single key over both."
weight = 26

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-026"
area = "configuration"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/app/config/load_test.go: TestLoad",
]
+++

You keep secrets and one-off changes out of the file: `SAURON_REPOSITORY_TOKEN` or `--set execution.scenario_timeout=45m` change one key. Key paths have no `spec.` prefix, and the `--repository-*` flags win over `--set`. The environment cannot declare a custom type or a plugin by itself; `--set` can.

## Acceptance

- Given a file with `execution.scenario_timeout: 45m` and `SAURON_EXECUTION_SCENARIO_TIMEOUT=1h`, when a command loads the configuration, then the timeout is one hour.
- Given `SAURON_EXECUTION_SCENARIO_TIMEOUT=1h` and `--set execution.scenario_timeout=2h`, when a command loads the configuration, then the timeout is two hours.

## Verification

`TestLoad` checks it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration).
{% </deep> %}
