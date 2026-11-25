+++
title = "Structured logs on the error output"
description = "The CLI shall write its logs as ECS JSON on the error output, tagged with `service.name` and `service.version`, and keep the standard output for the command's output."
weight = 101

[extra]
kind = "requirement"
audience = ["operator", "developer"]
level = "detail"
id = "NFR-OBS-001"
area = "logs"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/app/telemetry/logging_test.go: TestNewLogger",
]
+++

Your log pipeline can ingest Sauron's logs as they are, and a script can read a command's output without filtering log lines out of it.

## Acceptance

- Given any command, when it logs, then each line on the error output is one ECS JSON object with `service.name` and `service.version`.

## Verification

`TestNewLogger` checks it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Telemetry](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#telemetry).
{% </deep> %}
