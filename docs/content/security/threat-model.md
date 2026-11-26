+++
title = "Threat model"
description = "Every threat to Sauron in one table: the trust boundary its flow crosses, its STRIDE category and how far the controls answer it."
weight = 1
draft = true

[extra]
kind = "narrative"
audience = ["security", "developer", "operator"]
level = "reference"
listing = "threats"
+++

Each row of the table below is one threat, and its title opens the threat's page, which says how it could happen, what is exposed, how it is mitigated and what remains.

- **Boundary** is the trust boundary the threat's flow crosses, TB-1 to TB-5, as [Trust boundaries](@/security/trust-boundaries.md) describes them.
- **STRIDE** is the kind of harm: S spoofing, T tampering, R repudiation, I information disclosure, D denial of service, E elevation of privilege. A threat may have more than one.
- **Status** says how far the controls answer the threat: mitigated, partially mitigated when something remains, or an accepted gap when no control answers it. [Known gaps](@/security/known-gaps.md) lists what remains of each threat and every accepted gap.

The threats are not rated: no threat has a likelihood or an impact.

## Assumptions and scope
