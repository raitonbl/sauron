+++
title = "No credentials in the repository's or an engine's URL"
description = "If `repository.url` or an engine's `url` carries credentials or does not parse, then the CLI shall fail the configuration load with an error that names the key and never quotes the URL."
weight = 12

[extra]
kind = "requirement"
audience = ["product-owner", "security", "developer"]
level = "detail"
id = "NFR-SEC-012"
area = "credentials"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/app/config/repository_test.go: TestRepositoryValidate",
  "cli/internal/app/config/engine_test.go: TestEngineValidateArgoURL",
  "cli/internal/app/config/load_test.go: TestLoad",
]
+++

A token belongs in `repository.token` or an engine's `token`, or in the environment, never in a URL that is printed and recorded. The load fails before any mask exists, so the error quotes nothing. The rule holds whichever source gives the URL: the file, `--set`, `--repository-url` or `SAURON_REPOSITORY_URL`. The scheme and the host of these URLs are not checked.

## Acceptance

- Given `repository.url` of the form `https://user:token@host`, when a command loads the configuration, then it fails with `config: invalid: repository.url: holds credentials: set repository.token`, and the token is not in the message.
- Given an `argo-workflows` engine whose `url` holds a user and a password, when a command loads the configuration, then it fails with `config: invalid: engine "<name>": url: holds credentials: set token`.

## Verification

The tests named under "Verified by" cover both keys, a URL that does not parse, the environment and the overrides, and check that no message holds the secret.

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration).
{% </deep> %}
