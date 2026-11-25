+++
title = "Dynamic values that do not parse are reported"
description = "If a dynamic value does not parse or calls a function that is not allowed, then the CLI shall report it in `sauron validate`."
weight = 61

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-061"
area = "validate"
priority = "unset"
status = "implemented"
+++

Mistakes in dynamic values are found before the run. What a dynamic value fills to is known only when its step runs, so that is checked then.

## Acceptance

- Given a step whose dynamic value does not parse, when you validate its file, then the file is reported as `invalid`.

## Verification

No named test proves this behaviour, so its status is implemented: the CLI behaves as its source states.

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [The language](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-language).
{% </deep> %}
