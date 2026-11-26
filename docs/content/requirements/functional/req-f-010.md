+++
title = "Clean up after each scenario"
description = "When a scenario ends, whatever its outcome, the CLI shall undo what the scenario created on the Git host and the engine and remove the scenario's files."
weight = 10

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-010"
area = "cleanup"
priority = "must"

[[extra.criteria]]
id = "REQ-F-010.1"
given = "a scenario that created a branch and started a pipeline that still runs"
when = "the scenario fails"
then = "the branch is deleted and the pipeline is cancelled"

[[extra.criteria]]
id = "REQ-F-010.2"
given = "a commit the scenario pushed to a branch that already existed"
when = "the scenario ends"
then = "the commit is not undone"

[[extra.criteria]]
id = "REQ-F-010.3"
given = "`execution.post_execution_cleanup.enabled` is true and a scenario that opened a merge request"
when = "the scenario ends"
then = "the merge request is closed"

[[extra.criteria]]
id = "REQ-F-010.4"
given = "a scenario that downloaded a file"
when = "it ends"
then = "its folder and the file are gone"

[[extra.criteria]]
id = "REQ-F-010.5"
given = "a scenario whose workflow run never finishes"
when = "the scenario's timeout passes"
then = "the scenario ends as timed out and its cleanup runs"
+++

Operating safely: a test that triggers real CI must leave no branch, merge request, running pipeline or file behind, even when it fails, times out or is interrupted.

{% <deep title="Source"> %}
The exact values are in the CLI README, under [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration) and [The language](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-language).
{% </deep> %}
