+++
title = "Package sentences for Maven and npm"
description = "The CLI shall offer sentences that assert a Maven or npm package exists or does not, and download one as a scenario file."
weight = 49

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-049"
area = "artifacts"
priority = "unset"
status = "implemented"
+++

You check that a release job published its package. A coordinate is `groupId:artifactId[:extension[:classifier]]:version` for Maven and `name@version` for npm; a Maven `-SNAPSHOT` resolves to its newest build, and there is no version lookup such as `LATEST`.

## Acceptance

- Given an npm coordinate whose version is a dist-tag, when a package step runs, then it fails naming the coordinate's form.

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [The language](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-language).
{% </deep> %}
