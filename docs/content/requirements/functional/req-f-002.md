+++
title = "Trigger CI by changing the repository"
description = "When a step changes the repository, the CLI shall make the change in the configured Git host's project: a branch, staged files, the scenario's one commit, a merge request."
weight = 2

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-002"
area = "repository"
priority = "must"

[[extra.criteria]]
id = "REQ-F-002.1"
given = "`the project \"platform/payments-api\"`, a new branch and a staged file"
when = "`a commit is pushed` runs"
then = "the scenario's one commit of everything staged is pushed to that branch, which is created first"

[[extra.criteria]]
id = "REQ-F-002.2"
given = "a branch the scenario works on"
when = "`a merge request is opened into \"main\"` runs"
then = "a merge request (a pull request on GitHub) from that branch into `main` is open, any staged change committed first"

[[extra.criteria]]
id = "REQ-F-002.3"
given = "`the maven project version is staged as \"1.4.0\"`"
when = "the commit is pushed"
then = "the root `pom.xml` holds that version and the rest of the file is unchanged; the same for npm, go and the go toolchain"

[[extra.criteria]]
id = "REQ-F-002.4"
given = "a step that pushed a commit"
when = "a later step reads `.Git.Branch` or `.Git.Commit.SHA`"
then = "it gets the branch and the commit the repository produced"
+++

A CI reacts to Git events, so a scenario must cause the event whose effect it then asserts.

{% <deep title="Source"> %}
The exact values are in the CLI README, under [The language](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-language) and [Report directory](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#report-directory).
{% </deep> %}
