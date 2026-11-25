+++
title = "Search, filter and sort the sentences"
description = "The CLI shall give the vocabulary page two tabs, Sentences and Types and values, a search over both that every word must match, and a Source menu and a Sort on Sentences."
weight = 69

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-069"
area = "vocabulary"
priority = "unset"
status = "implemented"
+++

You find a sentence by words of its text, description or placeholders, narrow it to the core or to one plugin, and open a row to see its description, placeholders, table columns, example and a Copy button.

## Acceptance

- Given the page, when you type two words in the search box, then only the sentences that match both are shown.

## Verification

No named test proves this behaviour, so its status is implemented: the CLI behaves as its source states.

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [The vocabulary](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-vocabulary).
{% </deep> %}
