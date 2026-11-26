+++
title = "A report for people and scripts"
description = "The CLI shall write a run's result to the report directory: the run's overview for scripts and, for each scenario, a folder with its overview and its steps as written."
weight = 14

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-014"
area = "report"
priority = "should"

[[extra.criteria]]
id = "REQ-F-014.1"
given = "a run that finished with one failed scenario"
when = "a script reads the run's `overview.yaml`"
then = "its kind is `RunReport`, its status `finished` and its verdict `failed`"

[[extra.criteria]]
id = "REQ-F-014.2"
given = "a feature file or a book"
when = "`sauron run` writes its report"
then = "each scenario has one folder, `<report-dir>/[<book>/]<feature>/<scenario>`, with its `overview.yaml` and its `bdd.txt`"

[[extra.criteria]]
id = "REQ-F-014.3"
given = "a scenario that ran"
when = "you open its `bdd.txt`"
then = "it holds the scenario's title and each step with its keyword as written"

[[extra.criteria]]
id = "REQ-F-014.4"
given = "a report directory that holds a file or a folder"
when = "`sauron run` starts"
then = "it fails before any scenario runs"

[[extra.criteria]]
id = "REQ-F-014.5"
given = "a report directory that does not exist"
when = "`sauron run` starts"
then = "the folder and its parents are made"

[[extra.criteria]]
id = "REQ-F-014.6"
given = "a run that is still going"
when = "you read its `overview.yaml`"
then = "its status is `running` and the scenarios finished so far are there"
+++

A verdict on CI behaviour needs evidence a pipeline can gate on and a person can read: what ran where, which step failed and why.

{% <deep title="Source"> %}
The exact values are in the CLI README, under [Report directory](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#report-directory) and [Units of test](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#units-of-test).
{% </deep> %}
