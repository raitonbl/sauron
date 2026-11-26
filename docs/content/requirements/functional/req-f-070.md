+++
title = "Plugins are declared in the configuration"
description = "The CLI shall launch only the plugins declared by name under `plugins`, each with a `file` that exists and is executable, absolute or relative to `<home>/plugin/`."
weight = 70

[extra]
kind = "requirement"
audience = ["product-owner", "plugin-author", "developer"]
level = "detail"
id = "REQ-F-070"
area = "plugins"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/integration/plugin/registry_test.go: TestNewGrpcRegistry",
  "cli/internal/app/config/load_test.go: TestLoad",
]
+++

You add sentences by declaring a plugin binary, with optional `settings`, which the plugin's schema governs. A missing or non-executable file fails every command that launches the plugins, naming the plugin. Plugin names and setting keys reach the plugin in lower case.

## Acceptance

- Given a plugin whose `file` does not exist, when `sauron validate` starts, then it fails naming the plugin.

## Verification

`TestNewGrpcRegistry` and `TestLoad` check it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration).
{% </deep> %}
