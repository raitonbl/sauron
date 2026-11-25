+++
title = "The vocabulary needs no credentials"
description = "While producing the vocabulary, the CLI shall require no credentials, so a configuration whose repository has no token loads."
weight = 64

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-064"
area = "vocabulary"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/cmd/cmd_vocabulary_test.go: TestNewVocabularyCmdConfiguration",
]
+++

You can browse what scenarios may say without access to the Git host or engine: the command calls neither, has no `--repository-url` or `--repository-token`, and sends plugins no settings.

## Acceptance

- Given a configuration whose repository has no token, when you run `sauron vocabulary`, then it lists the vocabulary.

## Verification

`TestNewVocabularyCmdConfiguration` checks it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [The vocabulary](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-vocabulary).
{% </deep> %}
