+++
title = "A public view of the configuration"
description = "The CLI shall give dynamic values only the configuration's public view, which holds no token, no password and no plugin settings."
weight = 3

[extra]
kind = "requirement"
audience = ["product-owner", "security", "developer"]
level = "detail"
id = "NFR-SEC-003"
area = "secrets"
priority = "unset"
status = "implemented"
+++

Through dynamic values a scenario can read the repository's kind and URL, the engines, the execution settings and the registries, but never a token, a password or a plugin's settings.

## Acceptance

- Given a configuration with a repository token and a proxy password, when its public view is taken, then neither is in it.

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [The language](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-language) and [Report directory](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#report-directory).
{% </deep> %}
