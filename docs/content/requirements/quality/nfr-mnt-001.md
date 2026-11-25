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
priority = "unset"
status = "implemented"
+++

Plugin authors and Sauron always agree on the wire: a contract changed without regenerating its code is caught by CI.

## Acceptance

- Given a contract under `plugin-sdk/api/` changed without regenerating the code, when CI runs, then the proto drift check fails.

## Verification

No named test proves this behaviour, so its status is implemented: the CLI behaves as its source states.

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the SDK README under [CI](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#ci).
{% </deep> %}
