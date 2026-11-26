+++
title = "Versions and releases"
description = "How the plugin SDK is versioned and released, and what a plugin requires to build against it."
weight = 6

[extra]
kind = "narrative"
audience = ["plugin-author", "developer"]
level = "detail"
+++

The plugin SDK has a version of its own, and a plugin chooses the version it builds against. Two things carry a version: the SDK, and the protocol between Sauron and a plugin.

{% <takeaways> %}
- The SDK's version is the `version` in `plugin-sdk/package.json`, and a release is the Git tag `plugin-sdk/vX.Y.Z` of it.
- A plugin requires `github.com/delfimarime/sauron/plugin-sdk vX.Y.Z`.
- Releases are tagged by hand: no release workflow exists yet.
{% </takeaways> %}

## What you need

A Go module for your plugin. The SDK is a Go module in a subdirectory of Sauron's source tree, and Go finds such a module by tags prefixed with its path. That is why a release is the Git tag `plugin-sdk/vX.Y.Z` and not a bare `vX.Y.Z`.

## What you require

A plugin requires the module at the version of a tag:

`github.com/delfimarime/sauron/plugin-sdk vX.Y.Z`

## The protocol has its own version

The SDK's version and the protocol's are not the same number. The protocol is at version 5, and its version is in the handshake: when Sauron and your plugin speak different versions, the handshake fails before Sauron reads a sentence, with an error such as `incompatible API version … Plugin version: 5, Client versions: [2]`. The protocol's versions so far, and what each changed, are on [The protocol](@/extend/protocol.md). A change of the protocol version is a new major version of the SDK, and a new minor version while the SDK is at 0.x, so the SDK version you require tells you the protocol your plugin speaks.

## What is planned

The tags are made by hand today. A release workflow is on the [Roadmap](@/project/roadmap.md).

## What you get

A plugin that requires a tagged version of the SDK, and a protocol version that shows at the handshake when it does not match the host's.

{% <deep title="Exact rules"> %}
- [Versioning and releases](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#versioning-and-releases) in the Plugin SDK README.
- [Protocol](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#protocol): the protocol version and what each version changed.
{% </deep> %}
