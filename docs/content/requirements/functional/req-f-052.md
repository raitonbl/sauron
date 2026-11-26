+++
title = "Image sentences without a daemon"
description = "The CLI shall offer sentences that check an image exists or not, has given labels, is the same image as another, and save its digest, reading only its manifest and config from the registry."
weight = 52

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-052"
area = "artifacts"
priority = "unset"
status = "implemented"
+++

You check what a pipeline pushed to a container registry without pulling layers or running a container daemon. A reference needs a tag or a digest: an image with no tag is refused, never taken as `latest`.

## Acceptance

- Given an image reference with no tag, when an image step runs, then it fails instead of using `latest`.

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [The language](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-language).
{% </deep> %}
