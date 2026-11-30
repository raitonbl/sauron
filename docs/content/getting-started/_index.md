+++
title = "Getting started"
description = "Build the sauron binary from Sauron's source tree and check it, then find the pages each of the seven audiences starts with."
weight = 50
sort_by = "weight"
template = "docs.html"
page_template = "doc-page.html"

[extra]
kind = "task"
audience = ["non-technical", "product-manager", "product-owner", "operator", "developer", "plugin-author", "security"]
+++

This page builds the `sauron` binary from Sauron's source tree and checks it, then says, for each of the seven audiences, which pages to start with.

## Before you begin

- A copy of Sauron's source tree, and a shell at its root.

## Build the binary

1. From the root of Sauron's source tree, run `make cli/build`. It writes the binary to `cli/bin/sauron`.

`go install` does not work, because the CLI builds against the sibling plugin SDK.

## Check the binary

1. Check the binary with `sauron version`, which prints its name, version and commit:

   ```text
   sauron 0.0.1-SNAPSHOT (<commit>)
   ```

## Where each audience starts {#who-it-is-for}

Each page names, under its title, the audiences it is written for; a page that only lists other pages as cards names none. There are seven:

- **Non-technical:** you want to know what Sauron is and which problem it addresses, without reading code.
- **Product manager:** you want to know what Sauron offers its users.
- **Product owner:** you want to know what Sauron must do and how each requirement is accepted.
- **Operator:** you write the configuration file, run the `sauron` commands and read what a run reports. This audience includes whoever writes the feature files.
- **Developer:** you want to know how Sauron is built and why.
- **Plugin author:** you build a plugin binary with the plugin SDK to add sentences to the vocabulary.
- **Security:** you want to know what Sauron trusts, what threatens it and what answers each threat.

The table gives, for each audience, what its pages hold and the ones to start with.

| Audience | What you find | Start with |
|---|---|---|
| Non-technical | The problem Sauron addresses, what it does, and its concepts, without package or type names. | [Overview](@/concepts/overview.md), [Concepts](@/introduction/concepts.md) |
| Product manager | The same overview, the capabilities Sauron offers its users, and the people and systems around it. | [Overview](@/concepts/overview.md), {{ <ref id="FEAT-01" /> }}, [System context](@/concepts/architecture/system-context.md) |
| Product owner | The requirements, each with its acceptance criteria and the features that deliver it. | [Requirements](@/specification/requirements/_index.md), {{ <ref id="REQ-F-001" /> }}, {{ <ref id="NFR-SEC-001" /> }}, {{ <ref id="FEAT-01" /> }} |
| Operator | Guides to run Sauron, write scenarios, configure it and read the report; how a run behaves; the sentences a scenario can use. | [First run](@/tutorials/first-run.md), [Writing scenarios](@/use/writing-scenarios.md), [Language reference](@/use/language-reference.md), {{ <ref id="FEAT-02" /> }} |
| Developer | The systems Sauron works with, its containers and their workflows, and the decisions with the alternatives each one set aside. | [System context](@/concepts/architecture/system-context.md), [Containers](@/concepts/architecture/containers.md), [Running a collection](@/concepts/architecture/sauron-cli/running-a-collection.md), {{ <ref id="ADR-0001" /> }} (why a scenario is written only in the vocabulary's sentences) |
| Plugin author | What a plugin is and how to build one, the contract between Sauron and a plugin, and where a plugin sits in the architecture. | [Building a plugin](@/use/extend/building-a-plugin.md), [A minimal plugin](@/use/extend/building-a-plugin.md#a-minimal-plugin), {{ <ref id="FEAT-05" /> }}, [Sauron plugin](@/concepts/architecture/sauron-plugin/_index.md) |
| Security | The threats, the trust boundaries they cross, the controls that mitigate them, what stays open, and the security requirements. | [Threat model](@/concepts/threat-model.md), [Trust boundaries](@/concepts/threat-model.md#trust-boundaries), [Known gaps](@/specification/security/known-gaps.md), {{ <ref id="NFR-SEC-001" /> }} |

## What's next

- [First run](@/tutorials/first-run.md): from the built binary to a report.
