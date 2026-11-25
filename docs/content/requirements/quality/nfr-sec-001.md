+++
title = "The configuration's secrets are masked in the report, the logs and the traces"
description = "The CLI shall mask the configuration's secrets in the report directory, in the log lines and spans it writes to the error output, and in the traces it exports."
weight = 1

[extra]
kind = "requirement"
audience = ["product-owner", "security", "developer"]
level = "detail"
id = "NFR-SEC-001"
area = "secrets"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/app/config/secret_mask_test.go: TestSecretMask",
  "cli/internal/service/execution/monitors_test.go: TestWithSecretMaskingDecorator",
  "cli/internal/service/execution/report_test.go: TestReportDirectoryWriterRefusesNonEmptyDir",
  "cli/internal/cmd/cmd_root_test.go: TestNewMasksSecrets",
  "cli/internal/app/telemetry/logging_test.go: TestNewLoggerMasksStderr",
  "cli/internal/app/telemetry/logging_trace_file_core_test.go: TestTraceFileLogCore",
  "cli/internal/app/telemetry/tracing_secret_masking_client_test.go: TestSecretMaskingTraceClient",
]
origin = "reverse-engineered"
reviewed = false
+++

## Rationale

{% <callout kind="inferred"> %}
No source gives the reason. The likely one: a report, a CI log and a trace collector are read by people and systems that were never given the credentials.
{% </callout> %}

## Acceptance

- Given an error or a log line that holds a secret of the configuration, when it is written to the report or to the error output, then `***` stands in the secret's place.
- Given a span whose status, attributes or exception hold the secret, when it is written to a file, to the error output or to an exporter, then `***` stands in its place.

## Verification

The tests named under "Verified by" cover each path: the mask itself, the errors of the run's events, the error a command returns, the written report, the log lines and the spans.

{% <deep title="Source"> %}
The CLI README states the behaviour under [Report directory](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#report-directory) and [Telemetry](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#telemetry). Which values are secrets, and the shortest one that is masked, are in [secret_mask.go](https://github.com/Delfimarime/sauron/blob/main/cli/internal/app/config/secret_mask.go).
{% </deep> %}
