+++
title = "Every HTTP request logged at debug"
description = "While `log.level` is `debug`, the CLI shall log one line per HTTP request with its method, its URL without credentials or query, its status code or error, its duration and its trace."
weight = 104

[extra]
kind = "requirement"
audience = ["operator", "developer"]
level = "detail"
id = "NFR-OBS-004"
area = "logs"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/app/telemetry/http_client_test.go: TestLoggingTransportRoundTrip",
]
+++

When a step behaves oddly against a Git host, an engine or a file server, the debug log shows every request it made and how each one ended.

## Acceptance

- Given `log.level` `debug`, when a step makes a request, then a log line holds `http.request.method`, `url.full` without its query, and `http.response.status_code`.

## Verification

`TestLoggingTransportRoundTrip` checks it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Telemetry](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#telemetry).
{% </deep> %}
