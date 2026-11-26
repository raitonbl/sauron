+++
title = "Validate before running"
description = "When the user runs `sauron validate <path>`, the CLI shall check every feature file of the feature file or book without credentials, give each a verdict, `ok` or `invalid`, and exit non-zero when one is invalid."
weight = 11

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-011"
area = "validate"
priority = "should"

[[extra.criteria]]
id = "REQ-F-011.1"
given = "a book or a feature file whose files all parse"
when = "you run `sauron validate` on it"
then = "it prints `ok` with the path of each feature file and exits zero"

[[extra.criteria]]
id = "REQ-F-011.2"
given = "a feature file that does not parse"
when = "you run `sauron validate` on it"
then = "it prints `invalid` with its path and exits non-zero"

[[extra.criteria]]
id = "REQ-F-011.3"
given = "a configuration whose repository has no token"
when = "you run `sauron validate`"
then = "it checks the files"

[[extra.criteria]]
id = "REQ-F-011.4"
given = "the default engine is Argo"
when = "you validate a scenario with the step `a workflow should be triggered`"
then = "that step is reported"

[[extra.criteria]]
id = "REQ-F-011.5"
given = "a custom type `environment` with the pattern `^[a-z]+$` and a step that writes `\"Prod\"` for it"
when = "you validate"
then = "it reports `{environment} \"Prod\": does not match ^[a-z]+$`"

[[extra.criteria]]
id = "REQ-F-011.6"
given = "a book and a feature file"
when = "you run `sauron validate` with both paths"
then = "it exits non-zero, refusing the second path"
+++

Operating safely: a mistake in a scenario is found before anything reaches the Git host or the engine, by anyone, with no token.

{% <deep title="Source"> %}
The exact values are in the CLI README, under [Commands and flags](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#commands-and-flags), [Units of test](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#units-of-test) and [The language](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-language).
{% </deep> %}
