+++
title = "Programs get only the environment allowed"
description = "The CLI shall give a program a scenario runs only the host's allowlisted variables and those `execution.commands.environment` lists, never a variable that starts with `SAURON_`."
weight = 10

[extra]
kind = "requirement"
audience = ["product-owner", "security", "developer"]
level = "detail"
id = "NFR-SEC-010"
area = "isolation"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/integration/builtin/process/process_test.go: TestRunnerRunEnvironment",
  "cli/internal/app/config/configuration_test.go: TestCommandsValidate",
]
+++

A program under test sees `PATH`, `HOME`, `TMPDIR`, `LANG`, `LC_ALL` and what you list, and never Sauron's own settings or credentials. Listing a `SAURON_` name is refused when the configuration loads.

## Acceptance

- Given `execution.commands.environment` listing a `SAURON_` variable, when a command loads the configuration, then it fails.

## Verification

`TestRunnerRunEnvironment` and `TestCommandsValidate` check it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration) and [The language](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-language).
{% </deep> %}
