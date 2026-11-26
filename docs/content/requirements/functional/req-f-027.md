+++
title = "Strict configuration values"
description = "If the configuration holds an unknown key or a value of another type than its key declares, then the CLI shall refuse it with an error naming the key's path, converting nothing."
weight = 27

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-027"
area = "configuration"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/app/config/load_strict_test.go: TestCheckSpec",
  "cli/internal/app/config/load_test.go: TestLoadRefusesWrongTypes",
  "cli/internal/app/config/load_strict_test.go: TestCheckValues",
]
+++

A misspelt key or a quoted number fails at once with the path to fix, instead of being ignored or guessed. Text from the environment and `--set` is parsed to the key's type, and text that does not parse is an error too. A plugin's `settings` are not checked here: they are checked against the plugin's schema when the plugins start.

## Acceptance

- Given `concurrency: "2"` under `execution` in the file, when a command loads it, then it fails naming `execution.concurrency` and the expected type.
- Given `--set execution.timeout=1m`, when a command loads the configuration, then it fails naming the unknown key `execution.timeout`.

## Verification

`TestCheckSpec`, `TestLoadRefusesWrongTypes` and `TestCheckValues` check it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration).
{% </deep> %}
