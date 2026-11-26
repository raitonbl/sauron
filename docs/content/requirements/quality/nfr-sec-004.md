+++
title = "No credentials inside HTTP URLs"
description = "If the proxy's URL, a server's URL or the URL of a file step carries credentials, then the CLI shall refuse it with an error that says where they belong and never holds the secret."
weight = 4

[extra]
kind = "requirement"
audience = ["product-owner", "security", "developer"]
level = "detail"
id = "NFR-SEC-004"
area = "credentials"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/app/config/http_test.go: TestHTTPValidate",
  "cli/internal/integration/service/toolkit_files_test.go: TestFileRefUnmarshalText",
  "cli/internal/integration/builtin/http/download_test.go: TestDownloadRefuses",
]
+++

Credentials have one place each, a server's `security` or the proxy's `username` and `password`, so they are never printed as part of a URL. A URL with `user:pass@` in a step is refused too. The rule covers `http.proxy.url`, `http.servers.<name>.url` and the URLs of the file steps. The repository's `url` and an engine's `url` follow a rule of their own, which fails the load.

## Acceptance

- Given an `http.servers` URL of the form `https://user:pass@host`, when a command loads the configuration, then it fails without printing the password.

## Verification

`TestHTTPValidate`, `TestFileRefUnmarshalText` and `TestDownloadRefuses` check it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration).
{% </deep> %}
