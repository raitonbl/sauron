+++
title = "Run a feature file or a book"
description = "When `sauron run <path> <report-dir>` is given a feature file or a book, the CLI shall run its scenarios, show their progress and, without colour, their summary, and exit non-zero when a feature file did not pass."
weight = 8

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-008"
area = "run"
priority = "must"

[[extra.criteria]]
id = "REQ-F-008.1"
given = "a feature file whose scenario passes"
when = "`sauron run` ends"
then = "it exits zero"

[[extra.criteria]]
id = "REQ-F-008.2"
given = "a feature file whose scenario fails"
when = "`sauron run` ends"
then = "it exits non-zero"

[[extra.criteria]]
id = "REQ-F-008.3"
given = "a book of two feature files"
when = "you run `sauron run` on it"
then = "the scenarios of both files run"

[[extra.criteria]]
id = "REQ-F-008.4"
given = "a run in which a scenario failed"
when = "it ends"
then = "the output holds each finished scenario's row with its status, `Failures:` with each failed scenario's error, and the totals"

[[extra.criteria]]
id = "REQ-F-008.5"
given = "the variable `CI` is set"
when = "`sauron run` runs with `--progress auto`"
then = "the progress table is appended on the error output, not redrawn"

[[extra.criteria]]
id = "REQ-F-008.6"
given = "a run in a terminal"
when = "it ends"
then = "its summary on the output holds no colour codes"
+++

The one command that tests the CI; its exit code lets a pipeline gate on the verdict, and its summary lands in CI logs and files.

{% <deep title="Source"> %}
The exact values are in the CLI README, under [Commands and flags](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#commands-and-flags) and [Units of test](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#units-of-test).
{% </deep> %}
