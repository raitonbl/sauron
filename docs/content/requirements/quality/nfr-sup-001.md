+++
title = "A software bill of materials and a vulnerability gate"
description = "The CLI's build shall produce a CycloneDX SBOM for each binary and fail when trivy finds a known HIGH or CRITICAL vulnerability in it."
weight = 701

[extra]
kind = "requirement"
audience = ["security", "developer"]
level = "detail"
id = "NFR-SUP-001"
area = "supply-chain"
priority = "unset"
status = "implemented"
+++

You know what each binary is made of, and a binary with a known serious vulnerability does not pass the build.

## Acceptance

- Given a dependency with a known CRITICAL vulnerability, when the build scans the binary's SBOM, then the build fails.

## Verification

No named test proves this behaviour, so its status is implemented: the CLI behaves as its source states.

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [CI](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#ci).
{% </deep> %}
