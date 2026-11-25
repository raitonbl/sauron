+++
title = "Run the scenarios of a feature file"
description = "When `sauron run <path> <report-dir>` is given a feature file, the CLI shall run its scenarios on the configured repository and engine and write their report to the report directory."
weight = 8

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-008"
area = "run"
priority = "unset"
status = "verified"
verified_by = [
  "integration-test/cli_test.go: TestRunDownloadsAndChecksAFile",
  "cli/internal/service/discovery/discovery_test.go: TestDiscoveryServiceDiscoverOnFs",
]
+++

This is the command that tests your CI: one feature file, the configuration you already have, and a folder for the report. A scenario names neither its engine nor its repository; the configuration does. A file that does not end in `.feature` is an error.

## Acceptance

- Given a feature file and an empty report directory, when you run `sauron run` on them, then its scenarios run and the report directory holds a folder for each.
- Given a path to a file that does not end in `.feature`, when you run `sauron run` on it, then it is an error.

## Verification

`TestRunDownloadsAndChecksAFile` and `TestDiscoveryServiceDiscoverOnFs` check it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Commands and flags](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#commands-and-flags), [Units of test](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#units-of-test) and [The language](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-language).
{% </deep> %}
