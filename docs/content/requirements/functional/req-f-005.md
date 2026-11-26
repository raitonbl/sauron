+++
title = "Check what CI published"
description = "The CLI shall offer sentences that fetch and check what a pipeline published: a file and its checksum, an archive's entries, a Maven or npm package and a container image."
weight = 5

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-005"
area = "artifacts"
priority = "must"

[[extra.criteria]]
id = "REQ-F-005.1"
given = "a server holding `app.zip` and its `SHA256SUMS`"
when = "a scenario downloads the file and checks it against the checksum file"
then = "the steps pass"

[[extra.criteria]]
id = "REQ-F-005.2"
given = "a checksum file that does not match the archive"
when = "the check runs"
then = "the step fails with the error that the archive has another sha256 checksum"

[[extra.criteria]]
id = "REQ-F-005.3"
given = "a downloaded archive"
when = "steps assert its entries (`should contain`, `should not contain`, `should contain exactly`, an entry `should match`)"
then = "each holds or fails on the archive's real entries"

[[extra.criteria]]
id = "REQ-F-005.4"
given = "`archive \"app\" entry \"VERSION\" is saved as \"version\"`"
when = "a later step reads `.Values.version`"
then = "it gets the entry's content"

[[extra.criteria]]
id = "REQ-F-005.5"
given = "a package that the registry has only after a few probes"
when = "`should exist` runs within its `pull_wait`"
then = "it passes once the package is there"

[[extra.criteria]]
id = "REQ-F-005.6"
given = "a host with no container daemon"
when = "`the image \"registry.example.com/payments-api:1.4.0\" should exist` runs"
then = "only the registry is asked for the manifest, with no daemon and no layers"

[[extra.criteria]]
id = "REQ-F-005.7"
given = "two steps of a scenario that download the same URL with the same headers, neither with `again`"
when = "the scenario runs"
then = "the server serves it once"

[[extra.criteria]]
id = "REQ-F-005.8"
given = "a file larger than `http.download.max_size`, which is 1GiB unless configured"
when = "`the file \"https://downloads.example.com/app/1.4.0/app-linux-amd64.zip\" is downloaded as \"app\"` runs"
then = "the step fails, saying the download is over the size limit, and the download is not retried"
+++

A pipeline's behaviour includes what it leaves behind; asserting "the job passed" is not enough.

{% <deep title="Source"> %}
The exact values are in the CLI README, under [The language](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-language), [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration) and [Service building blocks](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#service-building-blocks-internalintegrationservicelifecycle-serviceexpect).
{% </deep> %}
