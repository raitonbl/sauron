+++
title = "Run scenarios concurrently, a group in order"
description = "The CLI shall run the scenarios in no group in parallel, within the configured concurrency, and the scenarios of a group one at a time in the order written."
weight = 9

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-009"
area = "concurrency"
priority = "should"

[[extra.criteria]]
id = "REQ-F-009.1"
given = "`execution.concurrency` 2, three scenarios in no group and no engine cap"
when = "the run starts"
then = "at most two scenarios run at once"

[[extra.criteria]]
id = "REQ-F-009.2"
given = "the selected engine's `concurrency` is 1"
when = "the run starts"
then = "no more than one scenario runs at once"

[[extra.criteria]]
id = "REQ-F-009.3"
given = "two scenarios of the group `release` in two feature files"
when = "the run starts"
then = "the one written first finishes before the other starts"

[[extra.criteria]]
id = "REQ-F-009.4"
given = "a scenario tagged with two different groups"
when = "`sauron run` starts"
then = "it fails and no scenario runs"
+++

Operating safely: CI tests are slow and share one repository and one engine, so the run must be fast without overloading the engine or letting scenarios that must not overlap collide.

{% <deep title="Source"> %}
The exact values are in the CLI README, under [Units of test](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#units-of-test) and [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration).
{% </deep> %}
