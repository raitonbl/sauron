+++
title = "Git-only steps reported for another engine"
description = "While the engine `sauron validate` selects is not the repository's own CI, the CLI shall report each Git-only step of the files it checks."
weight = 59

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-059"
area = "validate"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/usecase/validate_use_case_test.go: TestValidateUseCaseExecuteChecksGitEngineSentences",
]
+++

A scenario that would fail on another engine is caught before the run. The engine is chosen as in `run`: `--engine`, else the default. An unknown name is an error, and with neither, the repository's own CI runs and nothing is reported.

## Acceptance

- Given the default engine is Argo, when you validate a scenario with the step `a workflow should be triggered`, then that step is reported.

## Verification

`TestValidateUseCaseExecuteChecksGitEngineSentences` checks it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Commands and flags](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#commands-and-flags) and [The language](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-language).
{% </deep> %}
