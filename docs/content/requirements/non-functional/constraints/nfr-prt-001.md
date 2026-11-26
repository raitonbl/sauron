+++
title = "Static binaries for macOS and Linux"
description = "The CLI shall ship as static binaries for macOS and Linux on amd64 and arm64, tested on Ubuntu and macOS."
weight = 401

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "NFR-PRT-001"
area = "platforms"
priority = "must"

[[extra.criteria]]
id = "NFR-PRT-001.1"
given = "the CLI's build"
when = "it ends"
then = "there is one static binary for each of macOS and Linux on amd64 and arm64"

[[extra.criteria]]
id = "NFR-PRT-001.2"
given = "a change to the CLI"
when = "its CI runs"
then = "the tests run on Ubuntu and on macOS"
+++

Operating it: Sauron runs where CI runs, on a developer machine or a runner, by copying one file.

{% <deep title="Source"> %}
The exact values are in the CLI README, under [CI](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#ci) and [Commands](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#commands).
{% </deep> %}
