+++
title = "Follow a workflow and assert its jobs, logs and artifacts"
description = "While a step waits on a workflow, the CLI shall follow the workflow a Git event triggered or a step started and assert it, its jobs, their logs and their artifacts until the condition holds, cannot hold, or the scenario's timeout ends it."
weight = 3

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-003"
area = "workflow"
priority = "must"

[[extra.criteria]]
id = "REQ-F-003.1"
given = "a commit the scenario pushed and the repository's own CI as the engine"
when = "`a workflow should be triggered` runs"
then = "it passes once the engine has started a workflow on that Git event"

[[extra.criteria]]
id = "REQ-F-003.2"
given = "a branch"
when = "`the workflow is started on the branch with the variables:` runs"
then = "the workflow starts on that branch and each row is passed as an input on GitHub, a pipeline variable on GitLab, a template parameter on Argo"

[[extra.criteria]]
id = "REQ-F-003.3"
given = "a workflow run"
when = "`the workflow status should be SUCCEEDED` runs"
then = "it waits until the run has that status, and fails at once when the run ends with another"

[[extra.criteria]]
id = "REQ-F-003.4"
given = "a workflow run"
when = "`the jobs should be:` runs with a table"
then = "it waits until every job of the table exists and matches each filled cell (`runs after`, `start`, `status`), other jobs allowed, and fails at once when a row can no longer hold"

[[extra.criteria]]
id = "REQ-F-003.5"
given = "a job that still runs"
when = "`job \"unit-test\" log should not match \"panic:\"` runs"
then = "it waits for the job to finish and holds if its log does not match"

[[extra.criteria]]
id = "REQ-F-003.6"
given = "a GitLab job with artifacts"
when = "`job \"build\" artifact \"dist/app.zip\" is downloaded as \"app\"` runs"
then = "it waits until the job has finished and the file at that path becomes the scenario file `app`"
+++

The heart of the problem: find the workflow the change caused, wait on it with no sleep and no `within`, and assert how the CI behaved (order, start mode, logs, what it kept), not only whether a job ran.

{% <deep title="Source"> %}
The exact values are in the CLI README, under [The language](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-language) and [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration).
{% </deep> %}
