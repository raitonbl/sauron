+++
title = "The binary reports its name, version and commit"
description = "The CLI shall print its name, its version and the commit it was built from when you run `sauron version`."
weight = 703

[extra]
kind = "requirement"
audience = ["security", "operator", "developer"]
level = "detail"
id = "NFR-SUP-003"
area = "supply-chain"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/cmd/cmd_version_test.go: TestVersion",
  "cli/internal/cmd/cmd_version_test.go: TestNewVersionCmd",
]
+++

You can tell which build of Sauron you are running and trace it to its source. The values are set when the binary is built; a build that sets none reports the version `dev` and the commit `none`. The same version and commit are written in each run's report.

## Acceptance

- Given a binary built as version `0.0.1-SNAPSHOT` from commit `abc`, when you run `sauron version`, then it prints `sauron 0.0.1-SNAPSHOT (abc)`.

## Verification

`TestVersion` and `TestNewVersionCmd` check it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Commands and flags](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#commands-and-flags) and [Entry point and wiring](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#entry-point-and-wiring).
{% </deep> %}
