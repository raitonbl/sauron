+++
title = "Literal values checked against their types"
description = "If a literal value is refused by its placeholder's type, built-in or custom, then the CLI shall report it in `sauron validate` with the message the step would fail with."
weight = 60

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-060"
area = "validate"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/usecase/validate_use_case_test.go: TestValidateUseCaseExecuteChecksValues",
  "cli/internal/usecase/fx_test.go: TestNewValidateFxOptionsChecksCustomValues",
]
+++

A value that breaks its type is found before the run, in the words the run would use. A value holding a dynamic value is not checked, and a step that no sentence matches is not reported.

## Acceptance

- Given a custom type `environment` with the pattern `^[a-z]+$` and a step that writes `"Prod"` for it, when you validate, then it reports `{environment} "Prod": does not match ^[a-z]+$`.

## Verification

`TestValidateUseCaseExecuteChecksValues` and `TestNewValidateFxOptionsChecksCustomValues` check it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Commands and flags](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#commands-and-flags).
{% </deep> %}
