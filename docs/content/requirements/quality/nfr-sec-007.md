+++
title = "Unsafe archive entries refused"
description = "If an archive entry has `..`, an absolute path, a symbolic or hard link, a device or a named pipe, then the CLI shall refuse it."
weight = 7

[extra]
kind = "requirement"
audience = ["product-owner", "security", "developer"]
level = "detail"
id = "NFR-SEC-007"
area = "archives"
priority = "unset"
status = "implemented"
+++

An archive under test cannot place a file outside where Sauron reads it, nor bring a link, a device or a named pipe with it.

## Acceptance

- Given a zip with an entry `../evil`, when a step reads the archive, then the entry is refused.

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration).
{% </deep> %}
