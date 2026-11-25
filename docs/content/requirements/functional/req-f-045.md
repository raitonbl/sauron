+++
title = "A scenario's files removed when it ends"
description = "When a scenario ends, the CLI shall remove the scenario's folder and every file in it."
weight = 45

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-045"
area = "cleanup"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/integration/initializer_test.go: TestRemoveDir",
]
+++

Files a scenario downloads, or a plugin writes, live only as long as the scenario, so a run leaves none of them on the machine that ran it.

## Acceptance

- Given a scenario that downloaded a file, when it ends, then its folder and the file are gone.

## Verification

`TestRemoveDir` checks it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the SDK README under [Packages](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#packages).
{% </deep> %}
