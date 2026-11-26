+++
title = "A transient network failure does not fail a scenario"
description = "When a download or a registry request fails transiently, the CLI shall retry it with a doubling backoff up to its configured attempts, the scenario's timeout ending it first when it comes first."
weight = 201

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "NFR-REL-001"
area = "network"
priority = "should"

[[extra.criteria]]
id = "NFR-REL-001.1"
given = "a server that answers 503 once and then the file"
when = "a download step runs with `http.download.max_attempts` of 3"
then = "the step passes"

[[extra.criteria]]
id = "NFR-REL-001.2"
given = "a server that answers 401"
when = "a download step runs"
then = "it fails at once"

[[extra.criteria]]
id = "NFR-REL-001.3"
given = "a scenario whose timeout passes during a download"
when = "it does"
then = "the download ends"
+++

Operating safely: a verdict on the CI must not flip because a file server hiccuped.

{% <deep title="Source"> %}
The exact values are in the CLI README, under [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration).
{% </deep> %}
