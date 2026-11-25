+++
title = "Mental model"
description = "The eight concepts the other pages use, in one diagram: book, feature, scenario, sentence, repository, engine, run and report."
weight = 2

[extra]
kind = "narrative"
audience = ["non-technical", "product-manager", "product-owner", "operator", "developer", "plugin-author", "security"]
level = "overview"
+++

{{ <diagram src="concepts" alt="A run runs one book or one feature and writes a report. A book holds features, a feature holds scenarios, and a scenario's steps are sentences. A scenario changes a repository and asserts on an engine." /> }}

{% <takeaways> %}
- A run takes one path, a feature file or a book of them, and writes a report.
- A scenario is one test in a feature file, and each of its steps is a sentence of the closed language.
- A scenario changes a repository and asserts on an engine.
{% </takeaways> %}

## The concepts

Six of the eight are terms of the [Glossary](https://github.com/Delfimarime/sauron/blob/main/README.md#glossary) in the root README, and are given here in its words. Report is not a Glossary term, and its words are the CLI README's. The Glossary's run is the engine's: its entry *Workflow (run)* is the pipeline or workflow execution the engine started or found, which these pages call a workflow run. A run here is one `sauron run`, in the CLI README's words.

| Concept | What it is | Stated in |
|---|---|---|
| Book | A directory of tests: the feature files directly inside it. | [Glossary](https://github.com/Delfimarime/sauron/blob/main/README.md#glossary) |
| Feature | A Gherkin file (`*.feature`). A feature file is a unit of its own, with its own verdict. | [Glossary](https://github.com/Delfimarime/sauron/blob/main/README.md#glossary) |
| Scenario | One test in a feature file. | [Glossary](https://github.com/Delfimarime/sauron/blob/main/README.md#glossary) |
| Sentence | A step of the closed language, declared as an expression. | [Glossary](https://github.com/Delfimarime/sauron/blob/main/README.md#glossary) |
| Repository | The Git host project a scenario changes: branches, staged files, commits, merge requests. | [Glossary](https://github.com/Delfimarime/sauron/blob/main/README.md#glossary) |
| Engine | What runs workflows and is asserted on: jobs, logs, artifacts, status. | [Glossary](https://github.com/Delfimarime/sauron/blob/main/README.md#glossary) |
| Run | `sauron run <path> <report-dir>` runs the scenarios of one feature file or book. | [Commands and flags](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#commands-and-flags) |
| Report | What `run` writes to `<report-dir>`: an overview of the run and, for each scenario, a folder with its overview, its steps as written, its logs and its traces. | [Report directory](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#report-directory) |

## How they relate

A run takes one path: a feature file, or a book. A book holds feature files, and a feature file holds scenarios. Each step of a scenario is one sentence.

A scenario changes its repository and asserts on its engine. The configuration, never the scenario, names the Git host and the engine.

Every run writes a report to the report directory it is given.

## Go deeper

- [Story](@/story.md): one scenario followed through a run.
- [System context](@/architecture/context.md): the Git hosts and engines Sauron works with.
- [The vocabulary](@/use/vocabulary.md): the sentences, for each repository and engine.
