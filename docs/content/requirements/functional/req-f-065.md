+++
title = "A document for tools"
description = "Where `--format json` or `--format yaml` is chosen, the CLI shall write the vocabulary document, indented by two spaces, to the standard output or to the file given."
weight = 65

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-065"
area = "vocabulary"
priority = "unset"
status = "implemented"
+++

Tools read the vocabulary as data instead of reading the page. With no file the document goes to the standard output, ready for a pipe.

## Acceptance

- Given `--format yaml` and a file name, when the command ends, then the file holds the vocabulary document.

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [The vocabulary](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-vocabulary).
{% </deep> %}
