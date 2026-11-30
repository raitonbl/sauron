+++
title = "Constraints"
description = "The constraints on how Sauron is built and shipped: the platforms its binaries run on and their supply chain, each stated as one sentence with its acceptance criteria."
weight = 3
aliases = ["requirements/non-functional/constraints/nfr-prt-001/", "requirements/non-functional/constraints/nfr-sup-001/", "requirements/constraints/"]

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"

[[extra.records]]
id = "NFR-PRT-001"
area = "platforms"
priority = "must"

[[extra.records.criteria]]
id = "NFR-PRT-001.1"
given = "the CLI's build"
when = "it ends"
then = "there is one static binary for each of macOS and Linux on amd64 and arm64"

[[extra.records.criteria]]
id = "NFR-PRT-001.2"
given = "a change to the CLI"
when = "its CI runs"
then = "the tests run on Linux, in a Debian container"

[[extra.records]]
id = "NFR-SUP-001"
area = "supply-chain"
priority = "should"

[[extra.records.criteria]]
id = "NFR-SUP-001.1"
given = "the CLI's build"
when = "it ends"
then = "each binary has a CycloneDX SBOM"

[[extra.records.criteria]]
id = "NFR-SUP-001.2"
given = "a dependency with a known CRITICAL vulnerability"
when = "the build scans the binary's SBOM"
then = "the build fails"

[[extra.records.criteria]]
id = "NFR-SUP-001.3"
given = "the built binary"
when = "you run `sauron version`"
then = "it exits zero and prints one line: its name, its version and, in parentheses, its commit"
+++

Each section below is one constraint: its title, the requirement in one sentence, why it is one, and its acceptance criteria, each with an anchor of its own. [Requirements](@/introduction/requirements/_index.md) lists every requirement in one table, with its area, its priority and the features that deliver it.

## Static binaries for macOS and Linux {#nfr-prt-001}

The CLI shall ship as static binaries for macOS and Linux on amd64 and arm64, tested on Linux in Debian containers; the macOS binaries are built and not tested.

Operating it: Sauron runs where CI runs, on a developer machine or a runner, by copying one file.

{% <devlab.details summary="Source"> %}
The exact values are in {{ <ref id="ADR-0022" /> }}.
{% </devlab.details> %}

## An SBOM, a vulnerability gate and a version for each binary {#nfr-sup-001}

The CLI's build shall produce a CycloneDX SBOM for each binary and the web app's packages, fail on a known HIGH or CRITICAL vulnerability in any, and stamp each binary with its version and commit.

Operating safely: the binary holds the tokens of the Git host and the engine, so what it is made of must be known and scanned, and a verdict must be traceable to the build that gave it.

{% <devlab.details summary="Source"> %}
The exact values are in [Commands and flags](@/use/commands.md#commands-and-flags).
{% </devlab.details> %}
