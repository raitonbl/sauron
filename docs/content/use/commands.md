+++
title = "Commands reference"
description = "The commands of the sauron binary, what each one does and needs, the flags each takes, its exit status and how it stops on a signal."
weight = 5

[extra]
kind = "narrative"
audience = ["operator"]
level = "reference"
+++

`sauron` has four commands of its own, `run`, `validate`, `vocabulary` and `version`, and two more: `completion` prints the autocompletion script for bash, fish, powershell or zsh, and `help` shows the help of any command. You give `run` and `validate` one path, a feature file or a book, and you pass `--config`, `--set` and `--engine` the same way to `run`, `validate` and `vocabulary`.

## The commands

| Command | What it does | What it needs |
|---|---|---|
| `sauron run <path> <report-dir>` | Runs the scenarios of a feature file or a book, writes their report to `<report-dir>` and shows the progress on the error output. | The repository's token, and a `<report-dir>` that does not exist or is empty. |
| `sauron validate <path>` | Checks the feature files before anything runs, one verdict per file, `ok` or `invalid`. | No credentials, no call to a Git host or engine. It launches every declared plugin, so their binaries must be there. |
| `sauron vocabulary [file]` (alias `vocab`) | Shows the sentences, placeholder types and dynamic values scenarios may use, as a page, as JSON or as YAML. | An engine, from `--engine` or the configuration's `default: true`. No credentials. |
| `sauron version` | Prints the name, version and commit. | Nothing: it loads no configuration. |
| `sauron completion bash\|fish\|powershell\|zsh` | Prints the autocompletion script for that shell. | Nothing. |
| `sauron help [command]` | Shows the help of `sauron` or of one command, as `--help` does. | Nothing. |

```sh
sauron run --config sauron.yaml --parameter base=<server URL> download.feature <report-dir>
sauron validate --config sauron.yaml download.feature
sauron vocabulary --config sauron.yaml --engine ci
```

`run`, `validate` and `vocabulary` each load the configuration once, before anything else starts. When you give a bad `--config`, override or value, you get one error line on the standard error.

A step that no sentence matches is not an error of `validate`; `run` errors that scenario as not implemented, so you check your steps against the [Language reference](@/use/language-reference.md).

The commands are the subject of four features: {{ <ref id="FEAT-01" /> }} and {{ <ref id="FEAT-02" /> }} for `run`, {{ <ref id="FEAT-03" /> }} for `validate` and {{ <ref id="FEAT-04" /> }} for `vocabulary`. A first walk through them is [Getting started](@/use/getting-started.md).

The settings each command reads are in [Configuration reference](@/use/configuration.md).

## Commands and flags {#commands-and-flags}

{% raw %}
- `sauron run <path> <report-dir>` runs the scenarios of one feature file or book (see [Units of test](@/use/writing-scenarios.md#units-of-test)), writes their report to `<report-dir>` (see [Report directory](@/use/report-and-telemetry.md#report-directory)) and shows its progress as a table on the error output while it runs (see `--progress`). At the end it prints, on the output, the table of every scenario that finished, in the order written (`NAME`, `FEATURE`, `GROUP`, `STATUS`, `STEP`, `AGE`), then `Failures:`, each failed scenario's row with where it stopped (`Setup:`, the step with its keyword as written, or `Cleanup:`) and its error, then the totals and `Report: <report-dir>`. That output is for people and never has colour; scripts read the report's `overview.yaml`. It exits non-zero when a feature file did not pass. A run that fails as a whole prints what ran, then fails; it prints nothing when no scenario finished.
  - `--progress auto|live|append|none` (`auto` by default) chooses the progress: `append` writes the table once, then a scenario's row only when a scenario's status changes (a step change alone writes nothing), and the footer after each finished scenario, when the run starts draining, and every 60s while nothing else was written, so a long wait never leaves the log silent (a started scenario is at its first step, and the steps skipped after a failure leave `STEP` at the one that failed); `live` redraws the table in place on the error output: the header, the scenarios still to finish and the footer stay at the bottom, redrawn on each change and each second, a finished scenario leaves them for the scrollback with its error block, a log line is printed above them, a narrow terminal shortens `NAME` first and then cuts each line, a short one gives up the pending scenarios first, then the running ones, then the header, and counts what it hides (`... 1 running, 4 pending hidden`), never the footer, and the table is erased before the output is printed; `auto` is `live` when the error output is a terminal, `CI` is not set and `TERM` is not `dumb`, and `append` otherwise; `live` falls back to `append`, silently, in the same cases; `none` writes nothing.
- `sauron validate <path>` checks the feature files of one feature file or book before anything runs, one verdict per feature file (`ok` or `invalid`). It calls no Git host or engine and needs no credentials, but it launches every declared plugin to read its sentences and the schema of its settings, and checks the settings against that schema as `run` does, without credentials: a required sensitive setting may be absent (see [`plugins`](@/use/configuration.md#configuration)). It never calls `Configure`, and the plugin binaries must be there. It reports:
  - a file that does not parse;
  - each Git-only step, when the engine (the default one, or `--engine`) is not the repository's own CI, and each step `the workflow is started on the merge request` when it is GitHub's own CI;
  - each literal value that its placeholder's type refuses, whatever the type (built-in or [custom](@/use/writing-scenarios.md#custom-placeholders), in Sauron's sentences or a plugin's), with the message the step would fail with when it runs (`validate: line 2: scenario "y": "deploy to \"Prod\"": {environment} "Prod": does not match ^[a-z]+$`). A value holding a dynamic value (`{{ }}`) is not checked. A step no sentence matches is not reported.

  Each file's path and error are masked as the error output is (see [Telemetry](@/use/report-and-telemetry.md#telemetry)), so a secret in a step or a folder name reads `***`. It exits non-zero when a file is invalid. A plugin that does not start, whose sentence names a type the configuration does not define (`plugin "<p>": sentence "<s>": runtime: "<s>": {<name>} is not a type the configuration defines`), or whose settings its schema refuses (`plugin "<p>": settings: <path>: <reason>`), fails it.
- `sauron vocabulary [file]` (alias `vocab`) shows what scenarios can be written with the configured repository, engine and plugins: see [The vocabulary](@/use/commands.md#the-vocabulary). It needs no credentials, and it neither checks the plugins' settings nor sends them.
- `sauron version` prints the name, version and commit. A build without ldflags is `dev` (`none`).

| Flag | `run` | `validate` | `vocabulary` |
|---|---|---|---|
| `--config <file>`, `--set key=value` (repeatable), `--engine <name>` | yes | yes | yes |
| `--repository-kind` | yes | no: rejected as unknown | yes |
| `--repository-{url,token}`, `--parameter name=value` (repeatable) | yes | no: rejected as unknown | no: rejected as unknown |
| `<report-dir>`, the second argument, required | yes | no | no |
| `--progress auto\|live\|append\|none` | yes | no | no |
| `--format html\|json\|yaml`, `--addr <host:port>` | no | no | yes |

**Signals:** the first SIGINT drains the run: no further scenario starts, and those waiting or not yet started are skipped (outcome `skipped`, reason drained), while those running finish their steps and clean up. Only a run's scenarios drain: a first SIGINT anywhere else (`validate`, `vocabulary`, or `run` while it starts and configures its plugins, or while it stops) cancels the command. A second SIGINT, or a SIGTERM at any time, cancels the run: scenarios that have not started are skipped (reason cancelled, or drained when a drain reached them first), and the step running in each scenario fails, which still cleans up. A third SIGINT kills the process.
{% endraw %}

## The vocabulary {#the-vocabulary}

{% raw %}
`sauron vocabulary [file]` (alias `vocab`) shows what scenarios can be written with the configuration: the sentences, every placeholder type and the dynamic values.

- **What it holds:**
  - the sentences usable with the configured repository and engine: the Git-only sentences are left out when the engine is not the repository's own CI, `the workflow is started on the merge request` also when it is GitHub's own CI, and every declared plugin's sentences are added;
  - every built-in placeholder type, used or not, and the configuration's custom types;
  - every field a dynamic value may read.
- **The engine:** it needs one, from `--engine` or the configuration's `default: true`; with none it fails with `vocabulary: the vocabulary depends on the engine; set --engine`. `--repository-kind` overrides the repository's kind.
- **Credentials:** it calls no Git host or engine, needs none, and has no `--repository-url` or `--repository-token`: a repository in the configuration with no token loads all the same.
- **Plugins:** it launches them and reads their sentences only: it neither checks their settings nor reads a `SAURON_PLUGIN_*` variable, and sends no settings, so a setting a plugin would refuse, or a stale variable, does not stop it.
- **Outputs**, by `--format` (default `html`):
  - `json` or `yaml`: the [document](@/use/language-reference.md#the-vocabulary-document) on the standard output, or written to `file`. JSON is indented by two spaces; YAML too.
  - `html` with `file`: one self-contained page written there.
  - `html` without `file`: the page served on `--addr` (default `127.0.0.1:0`, loopback on a free port). It prints `http://<addr>/`, answers only `GET /` (anything else is a 404), and stops on Ctrl-C, letting requests in flight finish for up to 5s. `--addr` is ignored otherwise.
  - An unknown format is an error before anything starts.

**The page** is one HTML file with its CSS, its script and the document inside; it loads nothing from anywhere else (no CDN, no web fonts) and follows the system's light or dark theme. Without JavaScript it shows a notice.
- The header shows the CLI's version (its commit on hover), the repository and the engine, and offers the document as `vocabulary.json` and `vocabulary.yaml`, generated in the page.
- Two tabs: **Sentences**, and **Types and values** (every type, custom ones tagged "from the configuration", with its schema; every dynamic value as `{{ .Path }}`).
- A search box over both tabs: every word must match a sentence's text, its description or its placeholders (names, types, table columns).
- On the Sentences tab only: a **Source** menu (All, then core and each plugin, with counts, searchable) and **Sort**: keyword then text (the default), text, or source then keyword then text. Keywords are always in the order Given, When, Then. A sentence's source is never shown on it.
- A row opens to show its full description, a Copy button (copying "Keyword text"), its placeholders with their types' descriptions and schemas, its table's columns (name, required, type) and its example. Several rows may be open at once.
{% endraw %}
