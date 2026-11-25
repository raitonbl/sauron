+++
title = "A vocabulary page that loads nothing else"
description = "The CLI shall write the vocabulary page so that it loads nothing from another host: no CDN, no web fonts."
weight = 502

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "NFR-USE-002"
area = "vocabulary"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/cmd/web/web_test.go: TestRender",
]
+++

The page works offline and behind a firewall, and opening it sends nothing anywhere. It follows the system's light or dark theme, and without JavaScript it shows a notice.

## Acceptance

- Given the generated page, when it is opened, then it requests nothing from another host.

## Verification

`TestRender` checks it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [The vocabulary](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-vocabulary).
{% </deep> %}
