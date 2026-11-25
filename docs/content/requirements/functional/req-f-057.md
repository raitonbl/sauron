+++
title = "Validate feature files before a run"
description = "When the user runs `sauron validate <path>`, the CLI shall check every feature file of the feature file or book, give each a verdict, `ok` or `invalid`, and exit non-zero when one is invalid."
weight = 57

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-057"
area = "validate"
priority = "unset"
status = "verified"
verified_by = [
  "integration-test/cli_test.go: TestValidate",
  "cli/internal/cmd/cmd_validate_test.go: TestValidateWith",
]
+++

You catch mistakes before anything runs: a file that does not parse, or a line that is not a step, makes it `invalid`, and the exit code lets a script stop there.

## Acceptance

- Given a book with one feature file that has a syntax error, when you run `sauron validate` on it, then that file is `invalid`, the others are `ok`, and the exit code is not zero.

## Verification

`TestValidate` and `TestValidateWith` check it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Commands and flags](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#commands-and-flags).
{% </deep> %}
