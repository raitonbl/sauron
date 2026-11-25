+++
title = "Registries found from the host's own settings"
description = "Where no server is named for Maven or npm, the CLI shall find the registry and its credentials in the host's Maven `settings.xml` or npm, pnpm or yarn files, without running any client."
weight = 51

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-051"
area = "artifacts"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/integration/builtin/http/download_test.go: TestMavenRepository",
  "cli/internal/app/config/load_host_test.go: TestResolveHost",
  "cli/internal/integration/builtin/npm/npm_test.go: TestRegistryResolveReadsTheClientsFiles",
]
+++

On a machine already set up for Maven or npm, package sentences work with no extra configuration, and Sauron stores no new secret. Maven falls back to Maven Central unless `settings.xml` declares a mirror of it.

## Acceptance

- Given a `settings.xml` with a mirror of Maven Central and its server's credentials, when a package step runs, then it reaches the mirror with those credentials.

## Verification

`TestMavenRepository`, `TestResolveHost` and `TestRegistryResolveReadsTheClientsFiles` check it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration).
{% </deep> %}
