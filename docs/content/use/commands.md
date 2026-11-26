+++
title = "Commands"
description = "The four commands of the sauron binary, what each one does and needs, the flags each takes, its exit status and how it stops on a signal."
weight = 2

[extra]
kind = "narrative"
audience = ["operator"]
level = "reference"
+++

`sauron` has four commands. You give `run` and `validate` one path, a feature file or a book, and you pass `--config`, `--set` and `--engine` the same way to `run`, `validate` and `vocabulary`.

## The four commands

| Command | What it does | What it needs |
|---|---|---|
| `sauron run <path> <report-dir>` | Runs the scenarios of a feature file or a book, writes their report to `<report-dir>` and shows the progress on the error output. | The repository's token, and a `<report-dir>` that does not exist or is empty. |
| `sauron validate <path>` | Checks the feature files before anything runs, one verdict per file, `ok` or `invalid`. | No credentials, no call to a Git host or engine. It launches every declared plugin, so their binaries must be there. |
| `sauron vocabulary [file]` (alias `vocab`) | Shows the sentences, placeholder types and dynamic values scenarios may use, as a page, as JSON or as YAML. | An engine, from `--engine` or the configuration's `default: true`. No credentials. |
| `sauron version` | Prints the name, version and commit. | Nothing: it loads no configuration. |

```sh
sauron run --config sauron.yaml --parameter base=<server URL> download.feature <report-dir>
sauron validate --config sauron.yaml download.feature
sauron vocabulary --engine ci
```

`run`, `validate` and `vocabulary` each load the configuration once, before anything else starts. When you give a bad `--config`, override or value, you get one error line on the standard error.

## Flags

| Flag | `run` | `validate` | `vocabulary` |
|---|---|---|---|
| `--config <file>`, `--set key=value` (repeatable), `--engine <name>` | yes | yes | yes |
| `--repository-kind` | yes | no: rejected as unknown | yes |
| `--repository-url`, `--repository-token`, `--parameter name=value` (repeatable) | yes | no: rejected as unknown | no: rejected as unknown |
| `<report-dir>`, the second argument, required | yes | no | no |
| `--progress auto\|live\|append\|none` | yes | no | no |
| `--format html\|json\|yaml`, `--addr <host:port>` | no | no | yes |

- With `--set` you override one key, written without the `spec.` prefix, such as `--set execution.scenario_timeout=45m`; the `--repository-*` flags win over it.
- With `--engine` you name a configured engine; it wins over the one marked `default: true`.
- With `--progress` you choose how `run` shows its progress. `auto`, the default, is `live` when the error output is a terminal, `CI` is not set and `TERM` is not `dumb`, and `append` otherwise; `none` writes nothing.
- With `--format` you choose what `vocabulary` writes: `html`, the default, is served on `--addr` until you press Ctrl-C, or written to `file` when one is given. `yaml` and `json` go to the standard output, or to `file`. See [The vocabulary](@/use/vocabulary.md).

## Exit status

- A non-zero exit from `run` tells you a feature file did not pass. A run that fails as a whole prints what ran, then fails.
- A non-zero exit from `validate` tells you a file is `invalid`, or a plugin did not start or its settings were refused.
- A step that no sentence matches is not an error of `validate`; `run` errors that scenario as not implemented, so you check your steps against [The vocabulary](@/use/vocabulary.md).

## Signals

- The first SIGINT you send to a run, Ctrl-C in a terminal, drains it: no further scenario starts, the scenarios waiting or not yet started are skipped, and the ones running finish their steps and clean up.
- When you send a second SIGINT, or a SIGTERM at any time, you cancel the run: scenarios that have not started are skipped, and the step running in each scenario fails, which still cleans up.
- A third SIGINT kills the process.
- Anywhere else, your first SIGINT cancels the command: in `validate`, in `vocabulary`, and in `run` while it starts and configures its plugins or while it stops.

The commands are the subject of four features: {{ <ref id="FEAT-01" /> }} and {{ <ref id="FEAT-02" /> }} for `run`, {{ <ref id="FEAT-03" /> }} for `validate` and {{ <ref id="FEAT-04" /> }} for `vocabulary`. A first walk through them is [Your first run](@/use/first-run.md).

The settings each command reads are in [Configuration](@/use/configuration.md).

{% <deep title="Exact rules"> %}
The source of truth is the CLI README:

- [Commands and flags](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#commands-and-flags): every flag, what each command prints, its exit status and its signals.
- [Units of test](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#units-of-test): the path a command takes.
- [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration): the sources of a setting, and what each command requires.
- [The vocabulary](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-vocabulary): the formats and the outputs of `vocabulary`.
{% </deep> %}
