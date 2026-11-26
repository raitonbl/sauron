+++
title = "Discover the vocabulary"
description = "When the user runs `sauron vocabulary`, the CLI shall show every sentence, placeholder type and dynamic value a scenario can use with the configured repository, engine and plugins, as a document for tools or as one self-contained page."
weight = 12

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-012"
area = "vocabulary"
priority = "should"

[[extra.criteria]]
id = "REQ-F-012.1"
given = "Sauron's own sentences"
when = "the vocabulary is generated"
then = "every one of them is listed with its example"

[[extra.criteria]]
id = "REQ-F-012.2"
given = "an Argo engine"
when = "you run `sauron vocabulary`"
then = "the Git-only sentences are not listed"

[[extra.criteria]]
id = "REQ-F-012.3"
given = "a configuration whose repository has no token"
when = "you run `sauron vocabulary`"
then = "it lists the vocabulary"

[[extra.criteria]]
id = "REQ-F-012.4"
given = "`--format yaml` and a file name"
when = "the command ends"
then = "the file holds the vocabulary document"

[[extra.criteria]]
id = "REQ-F-012.5"
given = "`--format html` and a file name"
when = "the command ends"
then = "the file is one page that requests nothing from another host when it is opened"

[[extra.criteria]]
id = "REQ-F-012.6"
given = "no file and no `--format`"
when = "you run `sauron vocabulary`"
then = "it prints `http://<addr>/` and serves the page there until Ctrl-C"
+++

A closed language is usable only if its author can see every sentence that applies to their repository, engine and plugins, offline or behind a firewall too.

{% <deep title="Source"> %}
The exact values are in the CLI README, under [The vocabulary](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-vocabulary) and [The vocabulary document](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-vocabulary-document).
{% </deep> %}
