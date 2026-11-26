+++
title = "Roadmap"
description = "The planned work on Sauron: signed macOS binaries and a release workflow."
weight = 4

[extra]
kind = "narrative"
audience = ["product-manager", "product-owner", "operator"]
level = "reference"
+++

Nothing on this page is a requirement: each row says what is true today and what is planned.

| Planned | Today | Source |
|---|---|---|
| Signed macOS binaries | The CLI's CI builds static macOS binaries for amd64 and arm64; they are not signed yet. | [CI pipeline](@/project/ci-pipeline.md) |
| A release workflow | A release of the plugin SDK is a Git tag made by hand; no release workflow exists yet. | [Versioning and releases](@/extend/plugin-contract.md#versioning-and-releases) |
