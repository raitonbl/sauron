+++
title = "Every launch failure reported"
description = "If a plugin cannot be launched or speaks another protocol version, then the CLI shall fail the command, report every launch failure in name order, and stop the plugins that started."
weight = 74

[extra]
kind = "requirement"
audience = ["product-owner", "plugin-author", "developer"]
level = "detail"
id = "REQ-F-074"
area = "plugins"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/integration/plugin/registry_test.go: TestGrpcRegistryLaunchReportsEveryFailureAndStopsWhatStarted",
  "cli/internal/integration/plugin/launcher_test.go: TestLauncher",
]
+++

You see every broken plugin at once, and no plugin process is left running. A plugin built for another protocol version is refused at the handshake.

## Acceptance

- Given two plugins that cannot start, when a command launches them, then both failures are reported, in name order.

## Verification

`TestGrpcRegistryLaunchReportsEveryFailureAndStopsWhatStarted` and `TestLauncher` check it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Plugins](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#plugins-internalintegrationplugin) and the SDK README under [Protocol](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#protocol).
{% </deep> %}
