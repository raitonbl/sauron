+++
title = "Requirements"
description = "Every functional and non-functional requirement of Sauron in one table, with its area, its priority and the features that deliver it."
weight = 4
sort_by = "weight"
aliases = ["requirements/catalogue/"]
template = "docs.html"

[extra]
kind = "narrative"
audience = ["product-manager", "product-owner", "operator", "developer", "plugin-author", "security"]
level = "reference"
listing = "requirements"
+++

The table lists the functional requirements (`REQ-F`), what Sauron does for you, then the non-functional ones (`NFR`), which come in two sets: the quality attributes (security, observability, reliability, performance, maintainability) and the constraints (platforms, supply chain). Each row links to the requirement's section of its page, which states it as one sentence, with its acceptance criteria and its source.

## How to read the table

- **Area** groups requirements on one subject, such as `report` or `plugins`. It never changes an ID.
- **Priority** says how central the requirement is to the problem Sauron solves: defining CI behaviour in one language and asserting it on any engine.
  - `must`: without it, Sauron does not solve the problem;
  - `should`: its users expect it, though Sauron solves the problem without it;
  - `could`: a useful extra.
- **Delivered by** names the features that satisfy the requirement.
