+++
title = "Validate needs no credentials"
description = "While validating, the CLI shall require no credentials, so a configuration whose repository has no token loads."
weight = 58

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-058"
area = "validate"
priority = "unset"
status = "implemented"
+++

Anyone who writes scenarios can validate them: `sauron validate` calls no Git host or engine. The plugin binaries must still be present, because their sentences are read.

## Acceptance

- Given a configuration whose repository has no token, when you run `sauron validate`, then it checks the files.

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Commands and flags](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#commands-and-flags) and [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration).
{% </deep> %}
