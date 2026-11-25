+++
title = "One repository on GitLab or GitHub"
description = "The CLI shall work with exactly one repository, of kind `gitlab` or `github`, on gitlab.com or the public GitHub when no `url` is given and on GitHub Enterprise for any other GitHub `url`."
weight = 29

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-029"
area = "configuration"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/app/config/configuration_test.go: TestConfigurationValidate",
  "cli/internal/integration/builtin/driver_clients_test.go: TestNewGitlabClient",
  "cli/internal/integration/builtin/driver_clients_test.go: TestNewGithubClient",
]
+++

The repository is the Git host project your scenarios change: its branches, staged files, commits and merge requests. You give its kind, URL and token in the configuration, with the `--repository-*` flags or with the `SAURON_REPOSITORY_*` variables.

## Acceptance

- Given a `github` repository with no `url`, when a command connects to the repository, then it uses the public GitHub service.

## Verification

`TestConfigurationValidate` checks the kinds, and `TestNewGitlabClient` and `TestNewGithubClient` check the service each `url` means; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration).
{% </deep> %}
