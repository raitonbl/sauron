+++
title = "The vocabulary of your configuration"
description = "When the user runs `sauron vocabulary` with an engine from `--engine` or the default, the CLI shall list the usable sentences, every placeholder type and every dynamic value."
weight = 63

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-063"
area = "vocabulary"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/usecase/vocabulary_use_case_test.go: TestVocabularyUseCaseExecute",
  "cli/internal/cmd/cmd_vocabulary_test.go: TestNewVocabularyCmd",
]
+++

You see what you can write for your repository and engine: the Git-only sentences are left out unless the engine is the repository's own CI, and every declared plugin's sentences are added. Without an engine it fails, asking you to set `--engine`.

## Acceptance

- Given an Argo engine, when you run `sauron vocabulary`, then the Git-only sentences are not listed.
- Given no `--engine` and no default engine, when you run `sauron vocabulary`, then it fails asking you to set `--engine`.

## Verification

`TestVocabularyUseCaseExecute` and `TestNewVocabularyCmd` check it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [The vocabulary](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-vocabulary).
{% </deep> %}
