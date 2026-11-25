+++
title = "Values checked before a step acts"
description = "If a value of a step is not valid for its placeholder's type, then the CLI shall fail the step before its method runs, naming the placeholder and the reason."
weight = 36

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-036"
area = "language"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/integration/vocabulary_test.go: TestCoreRejectsBeforeTheMethod",
  "cli/internal/integration/runtime/parameter_types_test.go: TestParameterTypeValue",
]
+++

A status Sauron does not know, a regular expression that does not compile or a relative URL fails clearly, before the step acts. Tables must have their header, and their cells are checked the same way.

## Acceptance

- Given a step that writes a status Sauron does not know, when the step runs, then it fails naming `{status}` and the unknown status.

## Verification

`TestCoreRejectsBeforeTheMethod` and `TestParameterTypeValue` check it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [The language](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-language).
{% </deep> %}
