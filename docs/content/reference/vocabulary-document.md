+++
title = "Vocabulary document"
description = "The vocabulary document that lists a configuration's sentences, placeholder types and dynamic values: its shape, its keys and their order, and its JSON Schema."
weight = 50

[extra]
kind = "reference"
audience = ["operator", "developer"]
+++

The document's JSON Schema is [vocabulary.schema.json](../../api/vocabulary/v1alpha1/vocabulary.schema.json) (draft 2020-12, no extra keys anywhere); the tests validate the command's output against it. A new format gets a new `apiVersion` and directory. Every key is always written, except a sentence's `block` and a plugin table's `columns`.

## The document {#the-vocabulary-document}

```yaml
apiVersion: sauron.raitonbl.github.io/v1alpha1
kind: Vocabulary
metadata:
  cli: {version: 1.0.0, hash: 0123abc}
  repository: gitlab      # the repository's kind
  engine: gitlab-ci       # the engine's name in the configuration
spec:
  types:
    - {name: duration, description: …, schema: {type: string, format: duration}, examples: [90s, 1h30m], builtin: true}
    - {name: environment, description: …, schema: {type: string, enum: [dev, staging, prod]}, examples: [dev, staging, prod], builtin: false}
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

## Order

Types by name; dynamic values by path; sentences by keyword (Given, When, Then), then text, then source.

## `types`

The built-ins are `string`, `int`, `float`, `bool`, their lists `[]string`, `[]int`, `[]float`, `[]bool`, `url`, `status`, `glob`, `regexp`, `duration`, `date`, `timestamp`, `size`, `enum`, and the blocks `table` and `docstring`. Each has a description and a JSON Schema (`duration` is `{type: string, format: duration}`, `status` an `enum` of the statuses). A custom type's schema is the keywords the configuration sets.

Each type also lists `examples`, values as a step writes them: `SUCCEEDED` and `FAILED` for `status`, `| name | status |` for `table`. A custom type's are the configuration's `examples`, else its `enum`; with neither, the list is empty. Only the configuration's custom types are listed: a project's apply only to its parameters, and a plugin's sentence that names another type refuses the plugin.

## `dynamicValues`

They are generated from the template data a scenario has, not written by hand; `<name>` and `<key>` stand for any key of a map (`.Parameters.<name>`, `.Values.<key>`).

## `sentences`

- `keyword` is the usual Gherkin keyword (a sentence matches under any keyword); plugins' sentences are always `Then`.
- `example` is a step as written in a scenario, without its keyword; a block follows on the next lines, indented by two spaces.
- `source` is `core` or the plugin's name, kept for filtering and sorting.
- A parameter's `name` and `type` are both the placeholder as written between its braces: a type in `types`, or `enum:<choices>` for the `enum` type. A column's `type` follows the same rule.
- `block.kind` is `table` or `docstring`. Sauron's tables list their columns; a plugin's table lists none.
