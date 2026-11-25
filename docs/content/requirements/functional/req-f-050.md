+++
title = "Waiting for a package or image to be published"
description = "While a registry answers not found or fails transiently, the CLI shall keep `should exist` and `is downloaded as` polling for up to the registry's `pull_wait`, and fail at once on any other error."
weight = 50

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-050"
area = "artifacts"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/integration/builtin/maven/maven_test.go: TestResolveWaitsForAMissingFile",
  "cli/internal/integration/builtin/toolkit_test.go: TestAwaitProbesOnThePollSchedule",
]
+++

A step can wait for a release job to publish a package or an image, while an error such as a 401 fails at once. `no … should exist` checks once.

## Acceptance

- Given a package that the registry has only after a few probes, when `should exist` runs within its `pull_wait`, then it passes once the package is there.

## Verification

`TestResolveWaitsForAMissingFile` and `TestAwaitProbesOnThePollSchedule` check it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration) and [The language](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-language).
{% </deep> %}
