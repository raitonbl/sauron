+++
title = "Validate"
description = "Sauron checks the feature files of a feature file or a book before anything runs, with no credentials, and gives each file one verdict, so a mistake is found before it reaches the Git host or the engine."
weight = 3
slug = "validate"

[extra]
kind = "feature"
audience = ["product-manager", "product-owner", "operator"]
level = "detail"
id = "FEAT-03"
acceptance = ["REQ-F-011.1", "REQ-F-011.2", "REQ-F-011.3", "REQ-F-011.5"]

[taxonomies]
requirements = ["REQ-F-011"]
elements = ["ctr.cli", "cmp.run.cmd", "cmp.run.usecase", "cmp.run.discovery", "cmp.int.catalog", "cmp.host.registry", "ctr.plugin"]
+++

**As an** operator, **I want** to check a feature file or a book before I run it, **so that** a mistake in a scenario is found without touching the Git host or the engine, and without a token.

```sh
sauron validate --config sauron.yaml download.feature
```

A step the configuration's types refuse is reported with the message the step would fail with when it runs:

```text
validate: line 2: scenario "y": "deploy to \"Prod\"": {environment} "Prod": does not match ^[a-z]+$
```

This is the message for a custom type `environment` whose pattern is `^[a-z]+$`. A step with a Git-only sentence is reported too when the engine is not the repository's own CI:

{% raw %}
```gherkin
Scenario: The pipeline starts
  Then a workflow should be triggered
```
{% endraw %}

A feature file that parses prints `ok`, its path and, in parentheses, its number of scenarios:

```text
ok       integration-test/testdata/book/smoke/merge_request.feature (1 scenarios)
```

{% <takeaways> %}
- One verdict per feature file, `ok` or `invalid`, before anything runs.
- No Git host and no engine are called, and no token is needed.
- The command exits non-zero when a file is invalid.
{% </takeaways> %}

## Behaviour

**You give a feature file or a book.** `sauron validate <path>` takes one path, a feature file or a book, and checks every feature file of it. A second path is refused and the command exits non-zero ({{ <ref id="REQ-F-011.6" /> }}). The flags `--config`, `--set` and `--engine` apply as for `run`; the repository's flags and `--parameter` are rejected as unknown, since nothing is sent to the Git host.

**Each file gets one verdict.** Each feature file that parses prints `ok` with its path and its number of scenarios, and each one that does not parse prints `invalid` with its path, so a book whose files all parse prints one `ok` per feature file. The command exits zero when every file is `ok` and non-zero when one is `invalid` ({{ <ref id="REQ-F-011.1" /> }}, {{ <ref id="REQ-F-011.2" /> }}).

**No credentials are needed.** The repository may have no token, and the files are checked all the same ({{ <ref id="REQ-F-011.3" /> }}). Nothing is called on the Git host or the engine.

**It reports what `run` would trip on.** Besides a file that does not parse, it reports each Git-only step when the engine, the default one or the one `--engine` names, is not the repository's own CI, so the step `a workflow should be triggered` is reported when the default engine is Argo Workflows ({{ <ref id="REQ-F-011.4" /> }}). It also reports each literal value its placeholder's type refuses, whatever the type, built-in or custom, in Sauron's sentences or a plugin's ({{ <ref id="REQ-F-011.5" /> }}). A value that holds a dynamic value is not checked, and a step that no sentence matches is not reported.

**Plugins are launched.** To read a plugin's sentences and the schema of its settings, the command starts every declared plugin, so its binary must be there. It checks the settings against the schema as `run` does, but a required sensitive setting may be absent. A plugin that does not start, whose sentence names a type the configuration does not define, or whose settings the schema refuses, fails the command.

**Secrets are masked.** Each file's path and error are masked as the error output is, so a secret in a step or in a folder name reads `***`.

{% <deep title="Exact rules"> %}
The source of truth is the CLI README:

- [Commands and flags](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#commands-and-flags): the arguments and flags of `validate`, what it reports and its exit status.
- [Units of test](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#units-of-test): what a feature file and a book are.
- [The language](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-language): the Git-only sentences, typed values and custom placeholders.
- [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration): the repository, the engines, `plugins` and `types`.
{% </deep> %}

{% <deep title="For engineers: where a check happens"> %}
The {{ <ref id="cmp.run.cmd" /> }} runs `validate` and prints each file's verdict. The validate use case of the {{ <ref id="cmp.run.usecase" /> }} resolves and parses the feature files with the same discovery and parser as `run`, the {{ <ref id="cmp.run.discovery" /> }}, and passes every step to the {{ <ref id="cmp.int.catalog" /> }} (`Catalog.Check`), which reports a sentence the engine cannot carry out and a literal value its type refuses, without running the step. The {{ <ref id="cmp.host.registry" /> }} launches the plugins with the application and checks their settings against their schemas, without configuring them. The full account is in the CLI README, under [Architecture](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#architecture). The versioned, strictly decoded configuration, and the commands that declare which credentials they need, are {{ <ref id="ADR-0021" /> }}.
{% </deep> %}
