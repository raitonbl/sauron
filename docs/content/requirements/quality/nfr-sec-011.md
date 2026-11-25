+++
title = "Package downloads checked for integrity"
description = "If a downloaded package does not match the checksum its registry publishes, then the CLI shall fail the step."
weight = 11

[extra]
kind = "requirement"
audience = ["product-owner", "security", "developer"]
level = "detail"
id = "NFR-SEC-011"
area = "integrity"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/integration/builtin/maven/maven_test.go: TestResolveSidecar",
  "cli/internal/integration/builtin/npm/npm_test.go: TestResolvedVerify",
]
+++

A package that was altered or cut short on its way is never handed to the steps that check it. Maven's sidecar and npm's `dist.integrity` or `dist.shasum` are the checksums used.

## Acceptance

- Given a Maven package whose `.sha512` sidecar does not match its bytes, when it is downloaded, then the step fails.

## Verification

`TestResolveSidecar` and `TestResolvedVerify` check it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [The language](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-language).
{% </deep> %}
