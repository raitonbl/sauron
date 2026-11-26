+++
title = "Assert on any engine"
description = "The CLI shall run a command's scenarios against the one repository, on GitLab or GitHub, and the one engine the configuration selects, the repository's own CI or Argo Workflows, a scenario naming neither."
weight = 4

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-004"
area = "engines"
priority = "must"

[[extra.criteria]]
id = "REQ-F-004.1"
given = "the engines `gitlab-ci` (the default) and `argo`"
when = "you run with `--engine argo`"
then = "the scenarios run on Argo"

[[extra.criteria]]
id = "REQ-F-004.2"
given = "the vocabulary of any engine"
when = "you read its `status` type"
then = "it lists the same seven statuses: `PENDING`, `RUNNING`, `WAITING`, `SUCCEEDED`, `FAILED`, `CANCELED`, `SKIPPED`"

[[extra.criteria]]
id = "REQ-F-004.3"
given = "the Argo engine"
when = "the step `a workflow should be triggered` runs"
then = "it fails"

[[extra.criteria]]
id = "REQ-F-004.4"
given = "a sentence its engine does not support (a job artifact on GitHub, a workflow artifact on GitLab, an artifact download or `CANCELED` on Argo)"
when = "the step runs"
then = "it fails"
+++

"Regardless of the provider": the same feature file runs on GitLab CI, GitHub Actions or Argo Workflows, which is where a standard way of testing pays off.

{% <deep title="Source"> %}
The exact values are in the CLI README, under [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration) and [The language](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-language).
{% </deep> %}
