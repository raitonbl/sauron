+++
title = "Writing scenarios"
description = "Which sentences a scenario may use, how a value is written, quoted and checked, what a dynamic value is, and what changes with the engine."
weight = 3

[extra]
kind = "narrative"
audience = ["operator"]
level = "detail"
+++

A scenario is written in Gherkin, and every step is one sentence of a closed vocabulary: the sentences Sauron declares and those of the plugins you declare, with no step code of yours ({{ <ref id="ADR-0001" /> }}). A scenario never names its engine or its repository: the configuration owns where and how it runs ({{ <ref id="ADR-0003" /> }}). There is no `within`: a scenario asserts how long a workflow or a job may take with `should take at most`.

{% <takeaways> %}
- Every step is a sentence that `sauron vocabulary` lists for your configuration.
- A sentence decides whether a value is quoted, and its placeholder's type decides which values it takes.
- A value may hold a dynamic value, filled when the step runs. Three sentences need the repository's own CI as the engine.
{% </takeaways> %}

## What you need

A configuration that names your repository, your engine and your plugins ([Configuration](@/use/configuration.md)). `sauron vocabulary` lists the sentences you may use with it, and needs no token ([The vocabulary](@/use/vocabulary.md)).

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

A job's name covers every member of a matrix job, and `name[values]` names one (`unit-test[linux, 18]`). Starting a workflow on the branch or the commit, and a user triggering a job, each have a second sentence that ends in `with the variables:` and a table of `name` and `value`:

```gherkin
When the workflow is started on the branch with the variables:
  | name        | value   |
  | ENVIRONMENT | staging |
  | DRY_RUN     | true    |
```

A step that no sentence matches errors its scenario as not implemented (reason `undefined`), and `sauron validate` does not report it.

## Placeholders and their types

The sentence writes `"{string}"` for a quoted value and `{string}` for a bare one, and your step writes the value the same way. Only the text types may be quoted: `{string}`, `{url}`, `{glob}`, `{regexp}` and `{[]string}`. Every other type is always bare:

- `int`, `float` and `bool`: a number and `true` or `false`; `status`: `PENDING`, `RUNNING`, `WAITING`, `SUCCEEDED`, `FAILED`, `CANCELED` or `SKIPPED`;
- `duration` (`90s`), `size` (`512MiB`), `date` (`2026-11-22`) and `timestamp` (`2026-11-22T10:00:00Z`);
- `enum`: one of the words the sentence lists.

A quoted value may hold any text, a quote written `\"`; a bare one holds no whitespace, except inside a dynamic value, and no quote. A quoted list quotes each item (`"api", "web"`), a bare one does not (`api, web`). A `glob` is a pattern where `*` matches any run of characters, `/` included, and `?` one character. A value is checked before the step acts: `{status} "DONE": service: unknown status: "DONE"`.

## Dynamic values

Any value of a step, a table cell or a doc string may hold a Go template, filled when the step runs, such as a parameter of the run or the commit's short SHA:

{% raw %}
```gherkin
Then job "publish" log should contain "{{ .Parameters.version }}"
And job "publish" log should contain "{{ .Git.Commit.ShortSHA | upper }}"
```
{% endraw %}

A template reads `.Parameters`, `.Values` (the scenario's shared values), `.Git`, `.MergeRequest`, `.Workflow`, `.Repository`, `.Engine`, `.Files` and `.Configuration`, which never holds a token or a plugin's settings. It calls only `trunc`, `lower`, `upper`, `replace`, `trimPrefix`, `trimSuffix`, `regexQuote` and `printf`. A missing value fails the step, naming it; there is no default. `sauron validate` reports a template that does not parse.

## Custom placeholders

A plugin's sentence may name a type the configuration defines, such as `the service is deployed to {environment}`. Sauron checks the value against the type before the plugin is called: `{environment} "Prod": does not match ^[a-z]+$`. `validate` reports a literal value the type refuses. The types are defined under `types` ([Configuration](@/use/configuration.md)).

## What differs by engine

- `the workflow is started on the merge request`, `a workflow should be triggered` and `no workflow should be triggered` need the repository's own CI. On another engine they fail when they run, and `validate` reports each one beforehand.
- GitHub has no stage, no job artifacts, no start on a pull request, and approvals without variables. GitLab has no workflow artifacts. Argo has no stage, no `CANCELED` and no artifact downloads, and a start on the branch needs a named branch.

## What you get

Steps from your configuration's vocabulary, their values checked before they act. The commands and their flags are in [Commands](@/use/commands.md).

{% <deep title="Exact rules"> %}
The source of truth is the CLI README:

- [The language](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-language): timing, quoting, typed values, dynamic values, custom placeholders, the package, image and run sentences, and what each provider does not support.
- [The vocabulary](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-vocabulary): what `sauron vocabulary` shows.
- [Commands and flags](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#commands-and-flags): what `validate` reports.
{% </deep> %}
