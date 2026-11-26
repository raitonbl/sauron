+++
title = "An SBOM, a vulnerability gate and a version for each binary"
description = "The CLI's build shall produce a CycloneDX SBOM for each binary, fail when trivy finds a known HIGH or CRITICAL vulnerability in it, and stamp each binary with the version and the commit that `sauron version` prints."
weight = 701

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "NFR-SUP-001"
area = "supply-chain"
priority = "should"

[[extra.criteria]]
id = "NFR-SUP-001.1"
given = "the CLI's build"
when = "it ends"
then = "each binary has a CycloneDX SBOM"

[[extra.criteria]]
id = "NFR-SUP-001.2"
given = "a dependency with a known CRITICAL vulnerability"
when = "the build scans the binary's SBOM"
then = "the build fails"

[[extra.criteria]]
id = "NFR-SUP-001.3"
given = "the built binary"
when = "you run `sauron version`"
then = "it exits zero and prints one line: its name, its version and, in parentheses, its commit"
+++

Operating safely: the binary holds the tokens of the Git host and the engine, so what it is made of must be known and scanned, and a verdict must be traceable to the build that gave it.

{% <deep title="Source"> %}
The exact values are in the CLI README, under [Commands](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#commands), [Commands and flags](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#commands-and-flags) and [CI](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#ci).
{% </deep> %}
