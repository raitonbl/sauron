+++
title = "A redirect elsewhere drops the credential"
description = "When a request that carries a server's credential is redirected outside that server, the CLI shall drop the credential."
weight = 5

[extra]
kind = "requirement"
audience = ["product-owner", "security", "developer"]
level = "detail"
id = "NFR-SEC-005"
area = "credentials"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/integration/builtin/http/download_test.go: TestDownloadRedirect",
]
+++

A file server that redirects a download to another host does not get your credential passed on to that host.

## Acceptance

- Given a server with basic credentials that redirects a download to another host, when the step follows the redirect, then the other host gets no `Authorization` header.

## Verification

`TestDownloadRedirect` checks it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration).
{% </deep> %}
