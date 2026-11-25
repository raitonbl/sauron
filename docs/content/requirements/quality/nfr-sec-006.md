+++
title = "No credentials in step headers"
description = "If a download step's headers set `Authorization`, `Proxy-Authorization`, `Cookie` or a header the matched server's security sets, then the CLI shall refuse the step."
weight = 6

[extra]
kind = "requirement"
audience = ["product-owner", "security", "developer"]
level = "detail"
id = "NFR-SEC-006"
area = "credentials"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/integration/builtin/http/download_test.go: TestDownloadRefuses",
]
+++

Credentials belong to `http.servers`, never to a scenario, so a feature file never holds a secret.

## Acceptance

- Given a download step with a `Proxy-Authorization` header, when it runs, then it fails saying credentials go in `http.servers`.

## Verification

`TestDownloadRefuses` checks it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration).
{% </deep> %}
