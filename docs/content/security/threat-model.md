+++
title = "Threat model"
description = "Every threat to Sauron in one table: the trust boundary its flow crosses, its STRIDE category and how far the controls answer it."
weight = 1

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

These are trusted:

- **The scenario author**, to write any Gherkin, and to name the registries, the URLs to download and the commands to run.
- **The plugin author.** The operator chooses which plugins to declare.
- **The configuration file**, as a whole, `plugins`, `http.servers` and `registries` included.
- **The container engine the host names** with `DOCKER_HOST`, `DOCKER_CONTEXT`, `CONTAINER_HOST` or `CONTAINER_CONNECTION`: it is the operator's choice.
- **The registry a scenario names**, and the token service that registry's challenge names, with the host's image credential: {{ <ref id="THR-008" /> }}, an accepted gap.
- **What is piped into a `sauron` command**, which holds no secret: {{ <ref id="THR-009" /> }}, an accepted gap.

Out of scope for release 1:

- the host's operating system;
- the CI engines and the Git hosts themselves;
- the network between the host and them.
