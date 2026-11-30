+++
title = "The language"
description = "Which sentences a scenario may use, how a value is written, quoted and checked, and what a dynamic value is."
weight = 30

[extra]
kind = "concept"
audience = ["operator"]
+++

A scenario is written in Gherkin, and every step is one sentence of a closed vocabulary: the sentences Sauron declares and those of the plugins you declare, with no step code of yours ({{ <ref id="ADR-0001" /> }}). [Units of test](@/concepts/units-of-test.md) says what names the Git host and the engine ({{ <ref id="ADR-0003" /> }}), and **Engines and timing** under [The language](@/reference/language.md#the-language) how a scenario bounds the time a workflow or a job may take.

## The sentences

The sentences fall into groups by what they work on:

| Group | A step |
|---|---|
| The repository: the project, a branch, staged files and versions, a commit, a merge request | `the branch "develop"`, `a merge request is opened into "main"` |
| The workflow: starting it, waiting for it, its status and duration | `the workflow status should be SUCCEEDED` |
| Jobs: existence, status, log, duration, the jobs as a table | `job "unit-test" status should be SUCCEEDED` |
| Files and archives: downloads, checksums, what an archive holds | `archive "app" should contain "bin/app"` |
| Packages and images: whether they exist, a package download, an image's labels | `the maven package "org.example:payments-api:1.4.0" should exist` |
| Programs and containers: running one, its exit code and output | `the exit code should be 0` |

[Language](@/reference/language.md) lists every sentence of Sauron for each Git host and engine, with its description, its example and its placeholders.

Which steps name a matrix job's member and which take variables is under **Jobs** and **Variables** in [The language](@/reference/language.md#the-language). Variables are a table under the step:

```gherkin
When the workflow is started on the branch with the variables:
  | name        | value   |
  | ENVIRONMENT | staging |
  | DRY_RUN     | true    |
```

A step that no sentence matches errors its scenario as not implemented (reason `undefined`); [`sauron validate`](@/reference/commands.md#sauron-validate) reports it beforehand.

## Placeholders and their types

Whether a value is quoted is its sentence's to say: see **Quoting** under [The language](@/reference/language.md#the-language). The types take these values:

- `int`, `float` and `bool`: a number and `true` or `false`; `status`: `PENDING`, `RUNNING`, `WAITING`, `SUCCEEDED`, `FAILED`, `CANCELED` or `SKIPPED`;
- `duration` (`90s`), `size` (`512MiB`), `date` (`2026-11-22`) and `timestamp` (`2026-11-22T10:00:00Z`);
- `enum`: one of the words the sentence lists.

How a value is quoted, which values each type takes, and the custom types a plugin's sentence may name are under [The language](@/reference/language.md#the-language).

## Dynamic values

A step's values may hold {{ <term id="dynamic-value" text="dynamic values" /> }}, such as a parameter of the run or the commit's short SHA:

{% raw %}
```gherkin
Then job "publish" log should contain "{{ .Parameters.version }}"
And job "publish" log should contain "{{ .Git.Commit.ShortSHA | upper }}"
```
{% endraw %}

What a template may read and call is under [The language](@/reference/language.md#the-language), and every field it may read is under [Dynamic values](@/reference/language.md#dynamic-values) in Language.

## What's next

- [Run a collection](@/tasks/run-a-collection.md): run the feature files of a directory with these sentences.
- [Language](@/reference/language.md): every sentence, placeholder type and dynamic value.
