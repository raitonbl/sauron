+++
title = "Language reference"
description = "Every sentence a scenario can use with GitLab or GitHub and their engines, every placeholder type and every dynamic value, and the vocabulary document that lists them."
weight = 3
aliases = ["use/vocabulary/", "vocabulary/gitlab-ci/", "vocabulary/gitlab-argo/", "vocabulary/github-ci/", "vocabulary/github-argo/"]

[extra]
kind = "narrative"
audience = ["operator", "developer"]
level = "reference"
+++

A deployment's language is the sentences below for its Git host and engine, plus the sentences of every plugin its configuration declares, and the placeholder types below plus the custom types its configuration defines. `sauron show vocabulary --config <file>`, with `--engine <name>` when the configuration has no default engine, shows exactly that language (`sauron export vocabulary` writes it to a file, and the web app shows it on its vocabulary pages): its sentences, every placeholder type, and the dynamic values a sentence may read. Plugins and custom types are declared in the [Configuration reference](@/use/configuration.md#configuration) (`plugins`, `types`), and a plugin's sentences are written as [Building a plugin](@/use/extend/building-a-plugin.md) shows.

The sentences, types and values on this page come from four vocabulary documents. The repository holds one configuration per Git host, with no token and no plugin, for GitLab and for GitHub. Each has two engines: `ci`, the repository's own CI (the default), and `argo`, Argo Workflows. The document of each of the four combinations is generated with the CLI built from the same tree as the site, and records the CLI version and hash that produced it. The flags and outputs of `show vocabulary` and `export vocabulary`, and the web app's vocabulary pages, are in [Commands reference](@/use/commands.md#the-vocabulary).

## Sentences common to every Git host and engine

These sentences are in all four documents. A placeholder links its type under [Placeholder types](@/use/language-reference.md#placeholder-types).

{{ <vocabulary part="common" /> }}

## What a Git host or an engine adds

A sentence below is in both documents of that Git host or of that engine, and in no other; a sentence of GitLab with its own CI is in that document alone. A part that adds no sentence says so.

### GitLab

{{ <vocabulary part="gitlab" /> }}

### GitHub

{{ <vocabulary part="github" /> }}

### The repository's own CI

These sentences need the repository's own CI as the engine; [The language](@/use/writing-scenarios.md#the-language) says what `validate` reports when the engine is another.

{{ <vocabulary part="ci" /> }}

### GitLab with its own CI

This sentence needs GitLab's own CI as the engine: GitHub cannot start a run on a pull request.

{{ <vocabulary part="gitlab-ci" /> }}

### Argo Workflows

{{ <vocabulary part="argo" /> }}

## Placeholder types

Every built-in type, with its JSON Schema. A configuration's custom types are added to this list in its own vocabulary.

{{ <vocabulary part="types" /> }}

## Dynamic values

Every field a dynamic value may read. How a template is written in a step is in [The language](@/use/writing-scenarios.md#the-language).

{{ <vocabulary part="values" /> }}

## The vocabulary document {#the-vocabulary-document}

```yaml
apiVersion: sauron.raitonbl.github.io/v1alpha1
kind: Vocabulary
metadata:
  cli: {version: 1.0.0, hash: 0123abc}
  repository: gitlab      # the repository's kind
  engine: gitlab-ci       # the engine's name in the configuration
spec:
  types:
    - {name: duration, description: …, schema: {type: string, format: duration}, builtin: true}
    - {name: environment, description: …, schema: {type: string, enum: [dev, staging, prod]}, builtin: false}
  dynamicValues:
    - {path: .Git.Branch, description: …}
    - {path: .Parameters.<name>, description: …}
  sentences:
    - keyword: Then
      text: the jobs should be {table}
      description: …
      example: |-
        the jobs should be:
          | name  | runs after | start | status    |
          | build |            | AUTO  | SUCCEEDED |
      source: core
      parameters: []
      block:
        kind: table
        columns: [{name: name, required: true, type: string}, …, {name: start, required: false, type: enum:AUTO,MANUAL}, {name: status, required: false, type: status}]
    - {keyword: Then, text: the service is deployed to {environment}, description: …, example: the service is deployed to staging, source: deployer, parameters: [{name: environment, type: environment}]}
```

- Its JSON Schema is [vocabulary.schema.json](../../api/vocabulary/v1alpha1/vocabulary.schema.json) (draft 2020-12, no extra keys anywhere); the tests validate the command's output against it. A new format gets a new `apiVersion` and directory.
- Every key is always written, except a sentence's `block` and a plugin table's `columns`.
- **Order:** types by name; dynamic values by path; sentences by keyword (Given, When, Then), then text, then source.
- **`types`:** the built-ins are `string`, `int`, `float`, `bool`, their lists `[]string`, `[]int`, `[]float`, `[]bool`, `url`, `status`, `glob`, `regexp`, `duration`, `date`, `timestamp`, `size`, `enum`, and the blocks `table` and `docstring`. Each has a description and a JSON Schema (`duration` is `{type: string, format: duration}`, `status` an `enum` of the statuses). A custom type's schema is the keywords the configuration sets.
- **`dynamicValues`** are generated from the template data a scenario has, not written by hand; `<name>` and `<key>` stand for any key of a map (`.Parameters.<name>`, `.Values.<key>`).
- **`sentences`:**
  - `keyword` is the usual Gherkin keyword (a sentence matches under any keyword); plugins' sentences are always `Then`.
  - `example` is a step as written in a scenario, without its keyword; a block follows on the next lines, indented by two spaces.
  - `source` is `core` or the plugin's name, kept for filtering and sorting.
  - A parameter's `name` and `type` are both the placeholder as written between its braces: a type in `types`, or `enum:<choices>` for the `enum` type. A column's `type` follows the same rule.
  - `block.kind` is `table` or `docstring`. Sauron's tables list their columns; a plugin's table lists none.
