+++
title = "Who this is for"
description = "What each of the seven audiences of this site finds here, and the pages each one starts with."
weight = 3

[extra]
kind = "narrative"
audience = ["non-technical", "product-manager", "product-owner", "operator", "developer", "plugin-author", "security"]
level = "reference"
+++

Each page of the sidebar names the audiences it is written for, under its title. There are seven:

- **Non-technical:** you want to know what Sauron is and which problem it addresses, without reading code.
- **Product manager:** you want to know what Sauron offers its users and what is planned.
- **Product owner:** you want to know what Sauron must do and how each requirement is accepted.
- **Operator:** you write the configuration file, run the `sauron` commands and read what a run reports. This audience includes whoever writes the feature files.
- **Developer:** you want to know how Sauron is built and why, and where a change goes.
- **Plugin author:** you build a plugin binary with the plugin SDK to add sentences to the vocabulary.
- **Security:** you want to know what Sauron trusts, what threatens it and what answers each threat.

The table gives, for each audience, what its pages hold and the ones to start with.

| Audience | What you find | Start with |
|---|---|---|
| Non-technical | The problem Sauron addresses, what it does, and its concepts, without package or type names. | [Story](@/story.md), [Concepts and glossary](@/concepts.md) |
| Product manager | The same overview, the capabilities Sauron offers its users, the people and systems around it, and the planned work. | [Story](@/story.md), {{ <ref id="FEAT-01" /> }}, [System context](@/architecture/context.md), [Roadmap](@/project/roadmap.md) |
| Product owner | The requirements, each with its acceptance criteria and the features that deliver it, and what release 1 does. | [All requirements](@/requirements/catalogue.md), {{ <ref id="REQ-F-001" /> }}, {{ <ref id="NFR-SEC-001" /> }}, {{ <ref id="FEAT-01" /> }}, [Status](@/project/status.md) |
| Operator | Guides to run Sauron, write scenarios, configure it and read the report; how a run behaves; the sentences a scenario can use. | [Getting started](@/use/getting-started.md), [Writing scenarios](@/use/writing-scenarios.md), [Language reference](@/use/language-reference.md), {{ <ref id="FEAT-02" /> }} |
| Developer | The systems Sauron works with, its containers and their workflows, the decisions with the alternatives each one set aside, and where each fact and rule of Sauron's source tree lives. | [System context](@/architecture/context.md), [Containers](@/architecture/containers/overview.md), [Running a book](@/architecture/containers/sauron-cli/running-a-book.md), {{ <ref id="ADR-0001" /> }} (why a scenario is written only in the vocabulary's sentences), [Contributing](@/project/contributing.md) |
| Plugin author | What a plugin is and how to build one, the contract between Sauron and a plugin, and where a plugin sits in the architecture. | [Building a plugin](@/extend/building-a-plugin.md), [A minimal plugin](@/extend/building-a-plugin.md#a-minimal-plugin), {{ <ref id="FEAT-05" /> }}, [Sauron plugin](@/architecture/containers/sauron-plugin.md) |
| Security | The threats, the trust boundaries they cross, the controls that mitigate them, what stays open, and the security requirements. | [Threat model](@/security/threat-model.md), [Trust boundaries](@/security/threat-model.md#trust-boundaries), [Known gaps](@/security/known-gaps.md), {{ <ref id="NFR-SEC-001" /> }} |
