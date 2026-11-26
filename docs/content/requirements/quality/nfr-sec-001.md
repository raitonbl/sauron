+++
title = "Secrets are masked in the report, the logs and the traces"
description = "The CLI shall mask the configuration's credentials and the values of sensitive plugin settings in the report directory, in the log lines and spans on the error output, in a command's error and in `validate`'s lines."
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
  "cli/internal/app/config/secret_mask_test.go: TestSecretMaskAdd",
  "cli/internal/app/config/secret_mask_test.go: TestSecretMaskAddWhileMasking",
  "cli/internal/app/fx_test.go: TestExecuteSuppliesTheMask",
  "cli/internal/integration/plugin/registry_test.go: TestGrpcRegistryStartResolvesSettings",
  "cli/internal/service/execution/monitors_test.go: TestWithSecretMaskingDecorator",
  "cli/internal/service/execution/report_test.go: TestReportDirectoryWriterRefusesNonEmptyDir",
  "cli/internal/cmd/cmd_root_test.go: TestNewMasksSecrets",
  "cli/internal/usecase/validate_use_case_test.go: TestValidateUseCaseExecuteMasksErrors",
  "cli/internal/app/telemetry/logging_test.go: TestNewLoggerMasksStderr",
  "cli/internal/app/telemetry/logging_trace_file_core_test.go: TestTraceFileLogCore",
  "cli/internal/integration/plugin/logger_test.go: TestNewHCLogger",
  "cli/internal/app/telemetry/tracing_secret_masking_client_test.go: TestSecretMaskingTraceClient",
  "cli/internal/app/telemetry/tracing_test.go: TestNewRecordingTracerMasksFiles",
  "cli/internal/app/telemetry/tracing_exporter_test.go: TestNewExporterMasksConsoleSpans",
]
+++

The credentials are known once the configuration loads; a sensitive plugin setting is known when the plugins start, and is added to the command's one mask before any plugin is configured and before any diagnostic is printed. A plugin's other settings are not masked.

## Acceptance

- Given an error or a log line that holds a secret of the configuration, when it is written to the report or to the error output, then `***` stands in the secret's place.
- Given a sensitive plugin setting set by its variable, when a log line, a span or an error holds its value, then `***` stands in its place.

## Verification

The tests named under "Verified by" cover the mask, its additions while in use, and each output it reaches.

{% <deep title="Source"> %}
The CLI README states the behaviour under [Report directory](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#report-directory) and [Telemetry](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#telemetry). Which values are secrets, and the shortest one that is masked, are in [secret_mask.go](https://github.com/Delfimarime/sauron/blob/main/cli/internal/app/config/secret_mask.go).
{% </deep> %}
