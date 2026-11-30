+++
title = "Concepts"
description = "The eight concepts the other pages use, in one diagram: book, feature, scenario, sentence, repository, engine, run and report; then the glossary of the terms Sauron uses."
weight = 2
aliases = ["mental-model/", "concepts/"]

[extra]
kind = "narrative"
audience = ["non-technical", "product-manager", "product-owner", "operator", "developer", "plugin-author", "security"]
level = "overview"
+++

{{ <diagram src="concepts" alt="A run runs one book or one feature and writes a report. A book holds features, a feature holds scenarios, and a scenario's steps are sentences. A scenario changes a repository and asserts on an engine." /> }}

{% <devlab.callout type="tip" title="Takeaways"> %}
- A run takes one path, a feature file or a book of them, and writes a report.
- A scenario is one test in a feature file, and each of its steps is a sentence of the closed language.
- A scenario changes a repository and asserts on an engine.
{% </devlab.callout> %}

## How they relate

A run takes one path: a feature file, or a book. A book holds feature files, and a feature file holds scenarios. Each step of a scenario is one sentence.

A scenario changes its repository and asserts on its engine. The configuration, never the scenario, names the Git host and the engine.

Every run writes a report to the report directory it is given.

## Go deeper

- [Overview](@/introduction/overview.md): one scenario followed through a run.
- [System context](@/architecture/context.md): the Git hosts and engines Sauron works with.
- [Language reference](@/use/language-reference.md): the sentences, for each repository and engine.

## Glossary {#glossary}

{% raw %}
| Term | Meaning |
|---|---|
| Feature / Scenario | A Gherkin file (`*.feature`), and one test in it. A feature file is a unit of its own, with its own verdict; scenarios in no group run in parallel, a group's one after another (see [Units of test](@/use/writing-scenarios.md#units-of-test)). |
| Book | A directory of tests: the feature files directly inside it. `run` and `validate` take one path, a feature file or a book. |
| Run | `sauron run <path> <report-dir>` runs the scenarios of one feature file or book (see [Units of test](@/use/writing-scenarios.md#units-of-test)) and writes their report to `<report-dir>` (see [Report directory](@/use/report-and-telemetry.md#report-directory)). Not a *Workflow (run)*, which is the engine's. |
| Report | What `run` writes to `<report-dir>`: an overview of the run and, for each scenario, a folder with its overview, its steps as written, its logs and its traces (see [Report directory](@/use/report-and-telemetry.md#report-directory)). |
| Step | One sentence of a scenario, with its block (a table or a doc string). The SDK's `step` package holds what a step works with: the value types and the run so far. |
| Sentence | A step of the closed language, declared as an expression. |
| Expression | How a sentence is written: words and typed placeholders, such as `job "{string}" should take at most {duration}` (`step/expression`). Quotes around a text placeholder make its value quoted in a step; without them it is bare. |
| Parameter type | A placeholder's type (`string`, `glob`, `regexp`, `status`, `duration`…), which names the one Go type its value delivers; `{table}` and `{docstring}` are blocks, not parameters. |
| Custom type | A placeholder type the configuration defines (`spec.types.<name>`, a JSON Schema of one simple type), which a plugin's sentence names as `{<name>}`; Sauron resolves it (`runtime.ParameterTypes`) and checks it, and the plugin receives the base value. |
| Vocabulary | The sentences a scenario may use with the configured repository, engine and plugins, every placeholder type and the dynamic values; `sauron show vocabulary` and `sauron export vocabulary` give it as the versioned `Vocabulary` document in JSON or YAML, and the web app shows it on its Vocabulary pages. |
| Runtime | How a step runs: the binder, the dynamic values and the State (`integration/runtime`). Generic: what is service-specific is injected. |
| Binder | What turns a step's text into a typed call: it captures each value, fills its dynamic values, decodes or converts it, and calls what the sentence is bound to, a Sauron method or a plugin's operation (`runtime.Binder`, `runtime.Invoker`). |
| Repository | The Git host project a scenario changes: branches, staged files, commits, merge requests. |
| Engine | What runs workflows and is asserted on: jobs, logs, artifacts, status. |
| CI | An engine that is the repository's own (GitLab CI, GitHub Actions); it reacts to Git events. |
| GitEngine | The contract of an engine that follows Git events. |
| MergeRequestStarter | The contract of an engine that starts a workflow on a merge request: GitLab's CI has it, GitHub's does not. |
| Service | An outside system a scenario drives (GitLab, GitHub, Argo Workflows): its contracts in `integration/service`, with their building blocks `lifecycle`, `expect` and `workspace`, and the built-in implementations in `builtin/*` (`gitlab`, `github`, `argo`). A built-in implementation is also called a provider. |
| Lifecycle | What a service keeps for one scenario: the worktree it edits, the runs it follows and what it must undo (`service/lifecycle`). |
| Driver | One scenario's repository and engine combined, as the vocabulary binds them; it also cleans up after the scenario. |
| State | One scenario's shared memory: values, files, the Git ref and the Workflow. Writable only while a step runs. |
| Scenario file | A file a scenario's steps and plugins share by name (its alias), as its path (`GetFile`/`SetFile`); a built-in step's download is one, and so is a file a plugin makes. It lives in the scenario's folder, inside its feature file's folder, inside the run's, and is removed when the scenario ends. |
| Toolkit | A scenario's built-in tool steps (downloads, checksums, archives, CI artifacts, files, packages, images, commands, containers), built on its Workspace, State and driver (`builtin.Toolkit`). They are not plugins. |
| Workspace | The building block that fetches a scenario's files into its folder: each source once, retried, size-capped (`integration/service/workspace`). |
| Role | The part of the State a component may touch (`RepositoryState`, `EngineState`, `CIState`, `FileState`, `ValueState`). |
| Git ref | The `GitRef` type: what the repository last produced: branch, SHA, event, merge request. |
| Workflow (run) | The pipeline or workflow execution the engine started or found. |
| Dynamic value | A `{{ … }}` template in a step, filled from the run context and the State before the method runs. |
| Run context | Read-only facts of the run: parameters, public configuration, repository, engine. |
| Extension | An out-of-process plugin adding sentences over gRPC, built with `plugin-sdk`. |
| Plugin | The process hosting an extension. |
| Protocol | What Sauron and a plugin agree on: the handshake, the generated gRPC code, the codec and trace propagation (`plugin-sdk/protocol`). |
{% endraw %}
