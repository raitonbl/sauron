+++
title = "Containers started for a scenario and removed after"
description = "The CLI shall run a container from an image to completion, start one detached, or run a command in a started one, and remove every container it started when the scenario ends."
weight = 56

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-056"
area = "programs"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/integration/builtin/toolkit_runs_test.go: TestToolkitContainers",
  "cli/internal/integration/builtin/container/container_test.go: TestCleanup",
]
+++

A scenario can start a service from the image a pipeline pushed, exercise it, and leave nothing running, passed or failed. A container gets none of the host's environment, and an alias that was not started fails the step, naming it.

## Acceptance

- Given a scenario that started a container, when it ends, passed or failed, then the container is removed.

## Verification

`TestToolkitContainers` and `TestCleanup` check it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [The language](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-language).
{% </deep> %}
