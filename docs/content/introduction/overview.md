+++
title = "Overview"
description = "The problem Sauron addresses, what it does about it, one scenario followed through a run, from the command to the report, and the pages each of the seven audiences starts with."
weight = 1
aliases = ["story/", "who-this-is-for/"]

[extra]
kind = "narrative"
audience = ["non-technical", "product-manager", "product-owner", "operator", "developer", "plugin-author", "security"]
level = "overview"
+++

```gherkin
Feature: Merge request pipeline

  Scenario: Deploy waits for a manual trigger
    Given the project "group/x"
    And the branch "develop"
    When a merge request is opened into "main"
    Then a workflow should be triggered
    And the jobs should be:
      | name      | runs after      | start  | status    |
      | unit-test | lint, sonarqube | AUTO   | SUCCEEDED |
      | deploy    | unit-test       | MANUAL | WAITING   |
    And job "unit-test" log should not match "panic:"
    When a user triggers job "deploy"
    Then job "deploy" status should be SUCCEEDED
    And the workflow status should be SUCCEEDED
```

{% <devlab.callout type="tip" title="Takeaways"> %}
- The problem: asserting how CI behaves, in one language, whatever the provider.
- Sauron runs scenarios written in a closed Gherkin vocabulary against GitHub, GitLab and Argo Workflows.
- A run acts on the Git host and the engine the configuration names, cleans up, and leaves its result as files.
{% </devlab.callout> %}

## The problem

CI providers such as Argo, GitHub and GitLab offer templates that execute a sequence of steps you can use for CI. The question is how to make assertions about the CI's behaviour, not only about whether a step or a job runs: by defining in simplified natural language what the behaviour should be, and asserting it.

Sauron addresses how to run such CI tests through a single language, whatever the provider. This is particularly interesting with two or more CI engines, where a standard way of testing has its value.

## What Sauron does

Sauron is a CLI that tests CI/CD workflows on GitHub, GitLab and Argo Workflows with scenarios written in a closed Gherkin vocabulary. Every step of the scenario above is a sentence of that vocabulary; a step that no sentence matches errors its scenario as not implemented.

The scenario names a project and a branch. The configuration, never the scenario, names the Git host and the engine.

## One run, start to report

You run `sauron run <path> <report-dir>`. The path is a feature file, or a book: a directory of them. Sauron parses every feature file before anything runs.

It carries out the steps in order: it opens a merge request from `develop` into `main`, waits for the workflow the engine starts on it, waits until the jobs match the table, checks a log, starts the job that waits for a person, and waits for that job and the workflow to succeed. After a step fails, the steps behind it are skipped.

When the scenario ends, passed or failed, Sauron cleans up: by default it closes the merge request it opened, and it cancels unfinished workflow runs.

The report directory holds the result. Its `overview.yaml` gives the run's verdict, `passed` or `failed`, and each scenario has a folder of its own: run as part of its book, this one's is `smoke/merge_request/Deploy-waits-for-a-manual-trigger/`.

## Who it is for {#who-it-is-for}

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
| Non-technical | The problem Sauron addresses, what it does, and its concepts, without package or type names. | this page, [Concepts](@/introduction/concepts.md) |
| Product manager | The same overview, the capabilities Sauron offers its users, and the people and systems around it. | this page, {{ <ref id="FEAT-01" /> }}, [System context](@/architecture/context.md) |
| Product owner | The requirements, each with its acceptance criteria and the features that deliver it. | [Requirements](@/introduction/requirements/_index.md), {{ <ref id="REQ-F-001" /> }}, {{ <ref id="NFR-SEC-001" /> }}, {{ <ref id="FEAT-01" /> }} |
| Operator | Guides to run Sauron, write scenarios, configure it and read the report; how a run behaves; the sentences a scenario can use. | [Getting started](@/use/getting-started.md), [Writing scenarios](@/use/writing-scenarios.md), [Language reference](@/use/language-reference.md), {{ <ref id="FEAT-02" /> }} |
| Developer | The systems Sauron works with, its containers and their workflows, and the decisions with the alternatives each one set aside. | [System context](@/architecture/context.md), [Containers](@/architecture/containers/overview.md), [Running a book](@/architecture/containers/sauron-cli/running-a-collection.md), {{ <ref id="ADR-0001" /> }} (why a scenario is written only in the vocabulary's sentences) |
| Plugin author | What a plugin is and how to build one, the contract between Sauron and a plugin, and where a plugin sits in the architecture. | [Building a plugin](@/use/extend/building-a-plugin.md), [A minimal plugin](@/use/extend/building-a-plugin.md#a-minimal-plugin), {{ <ref id="FEAT-05" /> }}, [Sauron plugin](@/architecture/containers/sauron-plugin/_index.md) |
| Security | The threats, the trust boundaries they cross, the controls that mitigate them, what stays open, and the security requirements. | [Threat model](@/architecture/security/threat-model.md), [Trust boundaries](@/architecture/security/threat-model.md#trust-boundaries), [Known gaps](@/architecture/security/known-gaps.md), {{ <ref id="NFR-SEC-001" /> }} |

## Go deeper

- {{ <ref id="ADR-0011" /> }}: why a script reads the report directory.
