+++
title = "Credentials only for a run"
description = "When `sauron run` loads the configuration, the CLI shall require the repository's token and the secrets of the `http.servers`, and fail saying where the token can be set."
weight = 28

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-028"
area = "configuration"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/app/config/requirement_test.go: TestCredentials",
  "cli/internal/cmd/flags_config_test.go: TestLoadConfig",
]
+++

Only the command that calls services needs credentials. Without the token, `sauron run` fails before anything runs and names `repository.token`, `--repository-token` and `SAURON_REPOSITORY_TOKEN`. An engine's token stays optional.

## Acceptance

- Given a configuration whose repository has no token, when `sauron run` starts, then it fails with an error naming the three ways to set the token.

## Verification

`TestCredentials` and `TestLoadConfig` check it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration).
{% </deep> %}
