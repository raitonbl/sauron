+++
title = "Run parameters given per run"
description = "The CLI shall take a run's parameters only from `--parameter name=value` or `SAURON_PARAMETER_<NAME>`, the flag winning, and refuse a `parameters` key in the configuration."
weight = 30

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-030"
area = "configuration"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/app/config/load_test.go: TestLoad",
]
+++

Parameters are a run's own values, such as a server's URL, and scenarios read them as dynamic values (`.Parameters.<name>`). A name is letters, digits and underscores, and a parameter that is not `name=value` is an error. No parameter is written to the report.

## Acceptance

- Given `--parameter base=https://example.test`, when a step reads `.Parameters.base`, then it gets that URL.
- Given a `parameters` key under `spec`, when a command loads the file, then it fails, directing you to `--parameter`.

## Verification

`TestLoad` checks it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration).
{% </deep> %}
