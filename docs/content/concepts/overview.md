+++
title = "Overview"
description = "The problem Sauron addresses, what it does about it, and one scenario followed through a run, from the command to the report."
weight = 10

[extra]
kind = "concept"
audience = ["non-technical", "product-manager", "product-owner", "operator", "developer", "plugin-author", "security"]
+++

This page follows the scenario below through one run, after the problem it answers and what Sauron does about it.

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

## The problem

CI providers such as Argo, GitHub and GitLab offer templates that execute a sequence of steps you can use for CI. The question is how to make assertions about the CI's behaviour, not only about whether a step or a job runs: by defining in simplified natural language what the behaviour should be, and asserting it.

Sauron addresses how to run such CI tests through a single language, whatever the provider. This is particularly interesting with two or more CI engines, where a standard way of testing has its value.

## What Sauron does

Sauron is a CLI that tests CI/CD workflows on GitHub, GitLab and Argo Workflows with scenarios written in a closed Gherkin vocabulary. Every step of the scenario above is a sentence of that vocabulary; a step that no sentence matches errors its scenario as not implemented.

The scenario names a project and a branch; [Units of test](@/concepts/units-of-test.md) says what names the Git host and the engine.

## One run, start to report

You run `sauron run -d <path> --name <name>`, or `-p <project>` for a project of Sauron's home. The path is a feature file, or a project: a directory of them. Sauron parses every feature file before anything runs.

It carries out the steps in order: it opens a merge request from `develop` into `main`, waits for the workflow the engine starts on it, waits until the jobs match the table, checks a log, starts the job that waits for a person, and waits for that job and the workflow to succeed. After a step fails, the steps behind it are skipped.

When the scenario ends, passed or failed, Sauron cleans up: by default it closes the merge request it opened, and it cancels unfinished workflow runs.

The report directory holds the result. Its `overview.yaml` gives the run's verdict, `passed` or `failed`, and each scenario has a folder of its own: run as part of its project, this one's is `smoke/merge_request/Deploy-waits-for-a-manual-trigger/`.

## What's next

- [Where each audience starts](@/getting-started/_index.md#who-it-is-for): the pages each of the seven audiences starts with.
- {{ <ref id="ADR-0010" /> }}: why a script reads the report directory.
