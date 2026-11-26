+++
title = "The plugin contract checked for drift"
description = "The SDK's CI shall fail when the generated plugin gRPC code differs from the protobuf contracts it is generated from."
weight = 601

[extra]
kind = "requirement"
audience = ["product-owner", "plugin-author", "developer"]
level = "detail"
id = "NFR-MNT-001"
area = "plugin-sdk"
priority = "could"

[[extra.criteria]]
id = "NFR-MNT-001.1"
given = "a contract under `plugin-sdk/api/` changed without regenerating the code"
when = "CI runs"
then = "the proto drift check fails"
+++

Extending the vocabulary is safe only while Sauron and a plugin agree on the wire.

{% <deep title="Source"> %}
The exact values are in the plugin SDK README, under [Protocol](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#protocol) and [CI](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#ci).
{% </deep> %}
