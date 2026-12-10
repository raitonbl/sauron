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
- **A project** is a directory of tests: the `.feature` files directly inside it and inside its folders one level down. A hidden folder (named `.…`), a folder that cannot be read, a folder deeper than one level, a folder reached through a symbolic link and every other file are ignored, and nothing reports them; only a project folder that cannot be read is an error; a project with no feature file is an error. A feature file is named by its path in the project, `/` separated on every system: `a.feature` at its root, `sub/a.feature` in its folder `sub`; a bare name such as `a.feature` names only the file at the root. The feature files are taken in the order of their paths, sorted. It is described by an [index file](@/reference/configuration.md#index-file) and a [values file](@/reference/configuration.md#values-file); a project of the web app is a folder of Sauron's home, or a folder of a Git repository ([Projects](@/concepts/projects.md)). Where the report puts each scenario of either is in [Report directory](@/reference/report-directory.md#report-directory).
- **Each feature file is a unit of its own** with its own verdict: it passes when every one of its scenarios passes, and the run passes when every feature file does.
- **Scenarios run in parallel**, at most N at once, N being the run's `--concurrency` (or the maximum concurrency of an execution made in the web app). Each takes one of the run's N slots when it starts and gives it back when it ends, groups included: while a scenario waits for a slot it shows `PENDING`, and when the run is drained or cancelled before it has one, it ends `CANCELLED` without running. Each row of a Scenario Outline is a scenario of its own. Outside a group no order is guaranteed, so scenarios may not assume an order or share what one leaves behind.
- **A group runs one scenario at a time.** A scenario tagged `@sauron_group_<name>`, on its Feature, a Rule, the Scenario or Outline, or an Examples table, belongs to the group `<name>`. A group's scenarios run one after another in the order written, across the feature files of the run (the files in path order). A scenario in two different groups is an error, and so is a group name with a `,`, a `~` or a `&&` (the tag filter would read it as an expression): `run` fails before any scenario runs, and `validate` reports it for its file.
- **Results and the report keep the order written**, groups or not.

## Presets {#presets}

A preset is a named set of parameter values, so that scenarios meant for different stages run side by side in one run. A scenario tagged `@sauron_preset_<name>`, on its Feature, a Rule, the Scenario or Outline, or an Examples table, reads the values of the project's [preset file](@/reference/configuration.md#preset-files) `<name>.preset.yaml` (or `.json`); the nearest tag wins, a Scenario's over its Feature's, and of two on one line the last. A scenario with no preset tag reads the project's values, as before.

- **A preset sets parameter values, nothing else:** the repository, the engine, the timeouts and the cleanup stay the configuration's.
- **A value given to the run wins over every preset,** so `--parameter` overrides a preset for every scenario of the run (the order: [Parameters](@/reference/configuration.md#parameters)).
- **A tag that names no preset file is not a problem:** its scenario reads the project's values, as one with no preset tag does. A preset's name holds lowercase letters, digits, underscores and dashes, and does not start with a dash; a tag with any other name is a problem `validate` reports with its scenario's line, as `PRESET`, and `run` refuses the project before any scenario runs.
- **The report keeps what each scenario ran with:** its preset and its preset's values ([Report directory](@/reference/report-directory.md#scenario-yaml)).
- **Presets are written in the web app or by an agent:** the project's [Presets tab](@/concepts/web-app.md#projects) and the [preset tools](@/concepts/ai-agents.md#the-tools) list them, with how many scenarios each tag names, and create, change, rename and remove their files.

## What's next

- [Overview](@/concepts/overview.md): one scenario followed through a run.
- [System context](@/concepts/architecture/system-context.md): the Git hosts and engines Sauron works with.
- [Language](@/reference/language.md): the sentences, for each repository and engine.
- [Glossary](@/reference/glossary.md): the terms Sauron uses.
