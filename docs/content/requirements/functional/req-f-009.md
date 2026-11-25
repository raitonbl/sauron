+++
title = "Run a book of feature files"
description = "When the path given to `sauron run` is a directory, the CLI shall run as a book the `.feature` files directly inside it, ignoring its subdirectories and other files, and refuse a book with none."
weight = 9

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-009"
area = "run"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/service/discovery/discovery_test.go: TestDiscoveryServiceDiscoverOnFs",
  "integration-test/cli_test.go: TestRunWritesReport",
]
+++

A book puts feature files that belong together in one folder, so one command runs them all and writes one report. Each feature file keeps a verdict of its own, and the report adds the book's folder above the feature files'.

## Acceptance

- Given a directory with two feature files and a subdirectory, when you run `sauron run` on it, then the scenarios of the two files run and the subdirectory is ignored.
- Given a directory with no feature file, when you run `sauron run` on it, then it is an error.

## Verification

`TestDiscoveryServiceDiscoverOnFs` and `TestRunWritesReport` check it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Units of test](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#units-of-test).
{% </deep> %}
