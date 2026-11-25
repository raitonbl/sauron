+++
title = "A self-contained page"
description = "Where `--format html` is chosen with a file, the CLI shall write one self-contained page there, showing the CLI's version, the repository and the engine."
weight = 66

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-066"
area = "vocabulary"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/cmd/cmd_vocabulary_test.go: TestVocabularyWithFile",
  "cli/internal/cmd/web/web_test.go: TestRender",
]
+++

You can share the page as one file: its styles, its script and the document are inside it. Its header also offers the document as `vocabulary.json` and `vocabulary.yaml`.

## Acceptance

- Given `--format html` and a file name, when the command ends, then the file is one page whose header names the version, the repository and the engine.

## Verification

`TestVocabularyWithFile` and `TestRender` check it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [The vocabulary](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-vocabulary).
{% </deep> %}
