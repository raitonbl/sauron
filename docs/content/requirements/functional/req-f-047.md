+++
title = "A size cap on downloads"
description = "If a download would exceed `http.download.max_size`, then the CLI shall fail it without retrying."
weight = 47

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-047"
area = "artifacts"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/integration/service/workspace/workspace_test.go: TestWorkspaceFetch",
]
+++

You bound how many bytes a download may write. An artifact the service reports as larger is refused before it is fetched.

## Acceptance

- Given a download larger than the limit, when the step runs, then it fails and the download is not retried.

## Verification

`TestWorkspaceFetch` checks it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration).
{% </deep> %}
