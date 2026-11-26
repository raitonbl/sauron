+++
title = "Progress on the error output"
description = "While `sauron run` runs, the CLI shall show its progress as a table on the error output, in the mode `--progress` names: `auto` (the default), `live`, `append` or `none`."
weight = 12

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-012"
area = "progress"
priority = "unset"
status = "implemented"
+++

The table goes to the error output, so the output keeps only the summary. With `auto` you get a live table in a terminal and an appended one in CI with no flag to set: it is `live` when the error output is a terminal, `CI` is not set and `TERM` is not `dumb`. `none` writes no progress.

## Acceptance

- Given the variable `CI` is set, when `sauron run` runs with `--progress auto`, then the table is appended, not redrawn.
- Given `--progress none`, when `sauron run` runs, then it writes no progress.

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Commands and flags](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#commands-and-flags).
{% </deep> %}
