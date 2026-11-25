+++
title = "Transient network failures retried"
description = "When a download or a registry request fails with a transport error, a stall, a 5xx, a 429 or a truncated body, the CLI shall retry it with a doubling backoff up to its configured attempts."
weight = 202

[extra]
kind = "requirement"
audience = ["operator", "developer"]
level = "detail"
id = "NFR-REL-002"
area = "network"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/integration/builtin/http/download_test.go: TestDownloadMarksTransientFailuresRetryable",
  "cli/internal/integration/builtin/http/download_test.go: TestDownloadFailuresAreNotRetried",
  "cli/internal/integration/service/workspace/retry_test.go: TestRetry",
  "cli/internal/integration/builtin/toolkit_retry_test.go: TestRetryingResolverRetriesTheRegistry",
]
+++

A flaky file server or registry does not fail your scenario on the first hiccup, while a 401, a 403 or another 4xx fails at once, as does a refused redirect.

## Acceptance

- Given a server that answers 503 once and then the file, when a download step runs with `http.download.max_attempts` of 3, then the step passes.

## Verification

`TestDownloadMarksTransientFailuresRetryable`, `TestDownloadFailuresAreNotRetried`, `TestRetry` and `TestRetryingResolverRetriesTheRegistry` check it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration).
{% </deep> %}
