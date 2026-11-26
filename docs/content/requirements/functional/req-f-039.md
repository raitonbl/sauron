+++
title = "Git-only sentences need the repository's CI"
description = "If a Git-only sentence runs while the engine is not the repository's own CI, then the CLI shall fail the step."
weight = 39

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-039"
area = "language"
priority = "unset"
status = "implemented"
+++

`the workflow is started on the merge request`, `a workflow should be triggered` and `no workflow should be triggered` need the repository's own CI as the engine (`$ref: repository`). With another engine, such as Argo, they fail when they run, and `sauron validate` reports them beforehand.

## Acceptance

- Given the Argo engine, when the step `a workflow should be triggered` runs, then it fails.

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [The language](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-language).
{% </deep> %}
