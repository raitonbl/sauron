+++
title = "Merge requests closed after a scenario"
description = "Where `execution.post_execution_cleanup.enabled` is true, the CLI shall close the merge requests a scenario opened once it has run, except one it names with `the merge request {int} is open`."
weight = 44

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-044"
area = "cleanup"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/integration/builtin/gitlab/repository_host_test.go: TestRepositoryCleanupClosesMergeRequestsOnlyWhenAsked",
  "cli/internal/integration/builtin/github/repository_host_test.go: TestRepositoryCleanupClosesPullRequestsOnlyWhenAsked",
]
+++

Merge requests a scenario opens to test your CI do not pile up. The setting is on by default; turn it off to keep them, or name one in the scenario to keep only that one.

## Acceptance

- Given the setting is on and a scenario opened two merge requests, naming one with `the merge request {int} is open`, when it ends, then only the other is closed.

## Verification

`TestRepositoryCleanupClosesMergeRequestsOnlyWhenAsked` and `TestRepositoryCleanupClosesPullRequestsOnlyWhenAsked` check it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration).
{% </deep> %}
