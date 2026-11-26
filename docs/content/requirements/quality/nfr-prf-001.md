+++
title = "Plugin launches bounded by the concurrency"
description = "The CLI shall launch the declared plugins concurrently, at most `execution.concurrency` at once, and list them in name order whatever order they finish in."
weight = 301

[extra]
kind = "requirement"
audience = ["product-owner", "plugin-author", "developer"]
level = "detail"
id = "NFR-PRF-001"
area = "plugins"
priority = "unset"
status = "implemented"
+++

Many plugins start in parallel without exceeding the concurrency you set, and their sentences and errors always come in the same order.

## Acceptance

- Given `execution.concurrency` 1 and two plugins, when they launch, then one starts after the other and both are listed in name order.

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Plugins](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#plugins-internalintegrationplugin).
{% </deep> %}
