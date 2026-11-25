+++
title = "Download and check files"
description = "The CLI shall offer sentences that download a file, check it against a checksum file, assert an archive's entries and save values from it for later steps."
weight = 46

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-046"
area = "artifacts"
priority = "unset"
status = "verified"
verified_by = [
  "integration-test/cli_test.go: TestRunDownloadsAndChecksAFile",
]
+++

You test what a pipeline publishes, not only whether its jobs pass: fetch the artifact, verify its checksum and look inside the archive.

## Acceptance

- Given a server holding `app.zip` and its `SHA256SUMS`, when a scenario downloads the file and checks it against the checksum file, then the steps pass.

## Verification

`TestRunDownloadsAndChecksAFile` checks it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [The language](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-language) and [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration).
{% </deep> %}
