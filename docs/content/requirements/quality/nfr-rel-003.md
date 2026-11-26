+++
title = "The scenario's timeout always wins"
description = "The CLI shall bound one download attempt only by its connect and read stall timeouts, the scenario's own timeout always ending it first when it comes first."
weight = 203

[extra]
kind = "requirement"
audience = ["operator", "developer"]
level = "detail"
id = "NFR-REL-003"
area = "network"
priority = "unset"
status = "implemented"
+++

A slow but steady download is never cut by a total deadline, a stalled one is retried, and no download outlives its scenario. Steps have no deadline of their own.

## Acceptance

- Given a download that stalls longer than `http.download.read_timeout`, when the step runs, then that attempt ends and the download is retried.
- Given a scenario whose timeout passes during a download, when it does, then the download ends.

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration).
{% </deep> %}
