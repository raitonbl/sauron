+++
title = "A versioned configuration file"
description = "If the configuration file lacks the expected `apiVersion` and `kind`, or has a top-level key other than `apiVersion`, `kind` and `spec`, then the CLI shall refuse it with an error naming what it expects."
weight = 25

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-025"
area = "configuration"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/app/config/load_test.go: TestLoad",
]
+++

The header says which format the file follows, and every setting lives under `spec`. A file of another format, or a setting put beside `spec`, is reported with the value Sauron expects. A header with no `spec` gives the defaults.

## Acceptance

- Given a file whose `kind` is not `Configuration`, when a command loads it, then it fails naming `Configuration`.

## Verification

`TestLoad` checks it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration).
{% </deep> %}
