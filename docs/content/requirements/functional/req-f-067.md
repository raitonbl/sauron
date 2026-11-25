+++
title = "The page served on a local address"
description = "Where `--format html` is chosen without a file, the CLI shall serve the page on `--addr`, print its URL, answer only `GET /`, and stop on Ctrl-C."
weight = 67

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-067"
area = "vocabulary"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/cmd/cmd_vocabulary_test.go: TestVocabularyWithServes",
]
+++

With no flags you get a page to open in your browser; by default it listens on the loopback address, on a free port. When you stop it, requests in flight get up to 5 seconds to finish, and any other request than `GET /` gets a 404.

## Acceptance

- Given no file and no `--format`, when you run `sauron vocabulary`, then it prints `http://<addr>/` and serves the page there until Ctrl-C.

## Verification

`TestVocabularyWithServes` checks it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [The vocabulary](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-vocabulary).
{% </deep> %}
