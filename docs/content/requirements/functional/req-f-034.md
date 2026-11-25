+++
title = "Choosing the engine"
description = "The CLI shall run a command's scenarios on the engine `--engine` names, else on the one marked `default: true`, else on the repository's own CI."
weight = 34

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-034"
area = "engines"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/app/config/configuration_test.go: TestConfigurationSelectEngine",
  "cli/internal/app/config/load_test.go: TestLoad",
]
+++

You switch engines per run without touching a scenario. At most one engine may be the default, a single engine is not the default unless it says so, and `--engine` must name a configured engine.

## Acceptance

- Given the engines `gitlab-ci` (the default) and `argo`, when you run with `--engine argo`, then the scenarios run on Argo.

## Verification

`TestConfigurationSelectEngine` and `TestLoad` check it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration).
{% </deep> %}
