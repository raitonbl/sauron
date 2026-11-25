+++
title = "Waiting steps poll until the scenario times out"
description = "While a sentence waits, the CLI shall probe at once and then at an interval doubling from `execution.poll.initial` up to `execution.poll.max`, until the condition holds or the scenario's timeout ends it."
weight = 40

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-040"
area = "language"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/integration/builtin/toolkit_test.go: TestAwaitProbesOnThePollSchedule",
]
+++

There is no `within`: a step waits as long as its scenario may take. `no workflow should be triggered` waits out the rest of the timeout before it passes, while `no job … should exist` checks once, after the workflow appears.

## Acceptance

- Given a registry that has a package only after a few probes, when a waiting step looks for it, then the step passes once a probe finds it.

## Verification

`TestAwaitProbesOnThePollSchedule` checks it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [The language](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-language) and [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration).
{% </deep> %}
