+++
title = "Static binaries for macOS and Linux"
description = "The CLI shall ship as static binaries for macOS and Linux on amd64 and arm64, tested on Ubuntu and macOS."
weight = 401

[extra]
kind = "requirement"
audience = ["operator", "developer"]
level = "detail"
id = "NFR-PRT-001"
area = "platforms"
priority = "unset"
status = "implemented"
+++

You run Sauron on a developer machine or a CI runner by copying one file, with no runtime to install. The binaries are cross-compiled on Ubuntu, and macOS binaries are not signed.

## Acceptance

- Given a release, when you list its binaries, then there is one per operating system and architecture named here.

## Verification

No named test proves this behaviour, so its status is implemented: the CLI behaves as its source states.

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [CI](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#ci).
{% </deep> %}
