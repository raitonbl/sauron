+++
title = "A closed set of sentences"
description = "The CLI shall offer sentences that start workflows, assert workflow and job status, duration, artifacts and logs, push commits, open merge requests, and check files, archives, packages, images and programs."
weight = 35

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-035"
area = "language"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/integration/vocabulary_test.go: TestCoreIsEverySentence",
]
+++

You write scenarios from a fixed vocabulary, never step code. How long a workflow or a job may take is the scenario's to say (`should take at most`). `sauron vocabulary` lists every sentence with an example for your repository, engine and plugins.

## Acceptance

- Given Sauron's own sentences, when the vocabulary is generated, then every one of them is listed with its example.

## Verification

`TestCoreIsEverySentence` checks it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [The language](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-language) and [The vocabulary](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-vocabulary).
{% </deep> %}
