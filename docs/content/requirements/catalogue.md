+++
title = "All requirements"
description = "Every functional and quality requirement of Sauron in one table, with its area, its priority, its status and the features that deliver it."
weight = 1

[extra]
kind = "narrative"
audience = ["product-manager", "product-owner", "operator", "developer", "plugin-author", "security"]
level = "reference"
listing = "requirements"
+++

The table lists the functional requirements (`REQ-F`), what Sauron does for you, then the quality requirements (`NFR`), how well it does it: security, observability, reliability, performance, portability, usability, maintainability and supply chain. Each row links to the requirement's page, which states it as one sentence, with its acceptance criteria, its verification and its source.

## How to read the table

- **Area** groups requirements on one subject, such as `report` or `plugins`. It never changes an ID.
- **Status** says how the requirement is proven:
  - `verified`: a named test proves it, and its page lists that test under "Verified by";
  - `implemented`: Sauron behaves as its source states, but no named test proves it.
- **Priority** says how much the requirement matters to a release:
  - `must`: a release does not ship without it;
  - `should`: important, but a release may ship without it;
  - `could`: wanted, when it costs little;
  - `unset`: no priority has been given yet.
- **Delivered by** names the features that satisfy the requirement.
