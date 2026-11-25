+++
title = "Credentials for file servers"
description = "When a request matches an `http.servers` entry by scheme, host and path prefix, the CLI shall send that server's credential, the longest prefix winning, and no credential when none matches."
weight = 32

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-032"
area = "configuration"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/integration/builtin/http/download_test.go: TestDownloadSecurity",
  "cli/internal/app/config/http_test.go: TestHTTPValidate",
]
+++

Download steps reach private file servers with no secret in the scenario. A server's credential is basic, bearer, a header, the repository's token, or read from `~/.netrc` or Maven's `settings.xml`, and the prefix ends on a `/` boundary.

## Acceptance

- Given servers for `https://a.example/` and `https://a.example/repo/`, when a step downloads `https://a.example/repo/app.zip`, then the second server's credential is sent.

## Verification

`TestDownloadSecurity` and `TestHTTPValidate` check it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration).
{% </deep> %}
