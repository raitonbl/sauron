+++
title = "A versioned vocabulary document"
description = "The CLI shall write the vocabulary document as a `Vocabulary` of its versioned `apiVersion`, valid against its JSON Schema, with every key written and its entries in a fixed order."
weight = 68

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-068"
area = "vocabulary"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/usecase/vocabulary_use_case_test.go: TestVocabularyUseCaseExecuteFollowsTheSchema",
  "cli/internal/usecase/vocabulary_use_case_test.go: TestVocabularyUseCaseExecuteOrder",
]
+++

Tools can rely on the document's shape, and a new format gets a new `apiVersion`. Types are ordered by name, dynamic values by path, and sentences by keyword, then text, then source.

## Acceptance

- Given any configuration, when the document is written, then it validates against the JSON Schema of its `apiVersion`.

## Verification

`TestVocabularyUseCaseExecuteFollowsTheSchema` and `TestVocabularyUseCaseExecuteOrder` check it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [The vocabulary document](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-vocabulary-document).
{% </deep> %}
