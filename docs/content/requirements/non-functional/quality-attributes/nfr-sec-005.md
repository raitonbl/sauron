+++
title = "Downloaded packages checked for integrity"
description = "If a downloaded package does not match the checksum its registry publishes, then the CLI shall fail the step."
weight = 5

[extra]
kind = "requirement"
audience = ["product-owner", "security", "developer"]
level = "detail"
id = "NFR-SEC-005"
area = "integrity"
priority = "should"

[[extra.criteria]]
id = "NFR-SEC-005.1"
given = "a Maven package whose `.sha512` sidecar does not match its bytes"
when = "it is downloaded"
then = "the step fails"

[[extra.criteria]]
id = "NFR-SEC-005.2"
given = "an npm package whose bytes do not match its `dist.integrity`"
when = "it is downloaded"
then = "the step fails"
+++

Operating safely: an assertion on a package means nothing if the bytes checked are not the bytes published.

{% <deep title="Source"> %}
The exact values are in the CLI README, under [The language](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-language).
{% </deep> %}
