+++
title = "The repository's own CI or Argo Workflows"
description = "The CLI shall accept as an engine either the repository's own CI (`$ref: repository`) or an Argo Workflows engine with a `url`, a `namespace` and a `refParameter`."
weight = 33

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-033"
area = "engines"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/app/config/configuration_test.go: TestConfigurationValidate",
]
+++

The same scenarios run on GitLab CI, GitHub Actions or Argo Workflows: you name the engines in the configuration, never in a scenario. Argo's `refParameter` is the template parameter that receives the branch or the commit SHA, and its `token` is optional.

## Acceptance

- Given an `argo-workflows` engine with no `namespace`, when a command loads the configuration, then it fails.

## Verification

`TestConfigurationValidate` checks it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration).
{% </deep> %}
