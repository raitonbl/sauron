+++
title = "Nothing that may be secret in the report"
description = "The CLI shall write to the report no run parameter, not even its name, and no token, password or plugin setting of the configuration."
weight = 2

[extra]
kind = "requirement"
audience = ["product-owner", "security", "developer"]
level = "detail"
id = "NFR-SEC-002"
area = "secrets"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/service/execution/report_test.go: TestRunOverviewWriter",
]
+++

The report directory records the configuration without its secrets and no parameter at all, so you can keep it or share it without leaking what the run was given.

## Acceptance

- Given a run with a parameter and a configuration with a token and plugin settings, when the run ends, then no report file holds the parameter's name or value, the token or the settings.

## Verification

`TestRunOverviewWriter` checks it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Report directory](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#report-directory).
{% </deep> %}
