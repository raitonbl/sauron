+++
title = "Group mistakes reported per file"
description = "If a scenario belongs to two groups, or a group name holds `,`, `~` or `&&`, then the CLI shall report it in `sauron validate` for its file."
weight = 62

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-062"
area = "validate"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/usecase/validate_use_case_test.go: TestValidateUseCaseGroupConflictMessage",
]
+++

The group mistakes that stop `sauron run` show up when you validate, on the file that holds them, while the other files keep their own verdict.

## Acceptance

- Given a book where one file tags a scenario with two groups, when you validate it, then only that file is `invalid`.

## Verification

`TestValidateUseCaseGroupConflictMessage` checks it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Units of test](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#units-of-test).
{% </deep> %}
