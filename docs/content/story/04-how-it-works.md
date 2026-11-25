+++
title = "One run, start to report"
description = "Sauron reads your scenarios, carries each one out on the Git host and the workflow engine, cleans up after it, and leaves a folder of files that says what happened."
weight = 4

[extra]
kind = "narrative"
audience = ["non-technical", "product-manager", "product-owner", "operator"]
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

This scenario is one of the repository's own [test fixtures](https://github.com/Delfimarime/sauron/blob/main/integration-test/testdata/book/smoke/merge_request.feature). The page follows it through a run.

{% <takeaways> %}
- You give Sauron two things: the scenarios to run, and a new or empty folder for the report.
- Each scenario acts on the Git host and the workflow engine your configuration names, then cleans up what it made.
- The result is files: one verdict for the run, and a folder of evidence for each scenario.
{% </takeaways> %}

## Before anything runs

You run `sauron run <path> <report-dir>`. The path is a feature file, or a book, which is a folder of feature files. The report directory is where the result goes.

Sauron reads every feature file before it starts a scenario, so a file it cannot read stops the run before any scenario starts.

The scenario names a project and a branch, not a server. Addresses, credentials, timeouts and cleanup belong to the configuration.

## While it runs

Sauron carries out the steps in order. Here it opens a merge request, waits for the workflow that follows, checks the jobs and a log, starts the manual job, and checks how the job and the workflow ended. When a step fails, the steps after it are skipped.

Scenarios that are in no group run in parallel, and a table on the error output shows where each one is.

When a scenario ends, passed or failed, Sauron cleans up: it closes the merge requests the scenario opened, deletes the branches it made, and cancels the workflow runs that have not finished.

## What it leaves

The report directory. Its `overview.yaml` gives the run's verdict, `passed` or `failed`, and lists every scenario. Each scenario has a folder of its own, with the scenario as it ran, step by step, its logs and its traces. Run as part of its book, this one's folder is `smoke/merge_request/Deploy-waits-for-a-manual-trigger/`.

The files are written while the run goes, so a run that is interrupted still leaves what it reached.

## Go deeper

- {{ <ref id="FEAT-13" /> }}: every file of the report and what it holds.
- {{ <ref id="ADR-0011" /> }}: why the result is files and not what the command prints.
- [System context](@/architecture/context.md): the people and systems around a run.
- [The vocabulary](@/use/vocabulary.md): the sentences a scenario can use.
