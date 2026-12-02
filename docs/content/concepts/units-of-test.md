+++
title = "Units of test"
description = "The eight concepts the other pages use, in one diagram: project, feature, scenario, sentence, repository, engine, run and report; then what a run takes, what it judges and how its scenarios overlap."
weight = 20

[extra]
kind = "concept"
audience = ["non-technical", "product-manager", "product-owner", "operator", "developer", "plugin-author", "security"]
+++

A run takes one path: a feature file, or a project. A project holds feature files, and a feature file holds scenarios. Each step of a scenario is one sentence.

{{ <diagram src="concepts" alt="A run runs one project or one feature and writes a report. A project holds features, a feature holds scenarios, and a scenario's steps are sentences. A scenario changes a repository and asserts on an engine." /> }}

A scenario changes its repository and asserts on its engine. The configuration, never the scenario, names the Git host and the engine.

Every run writes a report to the report directory it is given, or to a folder it makes when it is given none.

## Feature files, projects and groups {#units-of-test}

`run` and `validate` take one path: a **feature file** (`<feature>.feature`) or a **project** (`<project>/<feature>.feature`).

- **A feature file** must end in `.feature`; any other file is an error.
- **A project** is a directory of tests: the `.feature` files directly inside it. Its subdirectories and other files are ignored, and a project with no feature file is an error. It is described by an optional [index file](@/reference/configuration.md#index-file) and a [values file](@/reference/configuration.md#values-file); a project of the web app is a folder of Sauron's home, or a folder of a Git repository ([Projects](@/concepts/web-app.md#projects)). Where the report puts each scenario of either is in [Report directory](@/reference/report-directory.md#report-directory).
- **Each feature file is a unit of its own** with its own verdict: it passes when every one of its scenarios passes, and the run passes when every feature file does.
- **Scenarios in no group run in parallel**, at most N at once, N being the run's `--concurrency` (or the maximum concurrency of an execution made in the web app). Each takes one of the run's N slots when it starts and gives it back when it ends, and the groups draw on the same N slots: while a scenario waits for a slot it shows `PENDING`, and when the run is drained or cancelled before it has one, it is skipped without running. Each row of a Scenario Outline is a scenario of its own. No order is guaranteed, and scenarios of one feature file may overlap, so they may not assume an order or share what one leaves behind.
- **A group runs one scenario at a time.** A scenario tagged `@sauron_group_<name>`, on its Feature, a Rule, the Scenario or Outline, or an Examples table, belongs to the group `<name>`. A group's scenarios run one after another in the order written, across the feature files of the run (the files in path order), and it takes one of the run's N slots for each scenario while it runs. The groups and the scenarios in no group all draw on the same N slots: while a group's scenario waits for a slot it shows `PENDING`, and when the run is drained or cancelled before it has one, it is skipped without running. A scenario in two different groups is an error, and so is a group name with a `,`, a `~` or a `&&` (the tag filter would read it as an expression): `run` fails before any scenario runs, and `validate` reports it for its file.
- **Results and the report keep the order written**, groups or not.

## What's next

- [Overview](@/concepts/overview.md): one scenario followed through a run.
- [System context](@/concepts/architecture/system-context.md): the Git hosts and engines Sauron works with.
- [Language](@/reference/language.md): the sentences, for each repository and engine.
- [Glossary](@/reference/glossary.md): the terms Sauron uses.
