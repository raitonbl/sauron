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
priority = "could"

[[extra.criteria]]
id = "NFR-PRF-001.1"
given = "`execution.concurrency` 1 and two plugins"
when = "they launch"
then = "one starts after the other and both are listed in name order"
+++

Operating it: every command but `version` launches every plugin, so many plugins must not cost a start per plugin in sequence nor exceed the concurrency the operator set.

{% <deep title="Source"> %}
The exact values are in the CLI README, under [Plugins](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#plugins-internalintegrationplugin).
{% </deep> %}
