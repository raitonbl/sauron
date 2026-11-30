+++
title = "Commands reference"
description = "The commands of the sauron binary, the web app it serves with no command, what each command does and needs, the flags each takes, its exit status and how it stops on a signal."
weight = 50

[extra]
kind = "reference"
audience = ["operator"]
+++

`sauron` with no command starts the web app. It has five commands of its own: `run`, `validate`, `show vocabulary`, `export vocabulary` and `version`. Two more come with it: `completion` prints the autocompletion script for bash, fish, powershell or zsh, and `help` shows the help of any command. You give `run` and `validate` one path, a feature file or a collection, and you pass `--config`, `--set` and `--engine` the same way to every command that loads the configuration.

## The commands

| Command | What it does | What it needs |
|---|---|---|
| `sauron` | Starts the web app on this machine and prints its address. See [The web app](#the-web-app). | The repository's token, and an engine. |
| `sauron run <path> <report-dir>` | Runs the scenarios of a feature file or a collection, writes their report to `<report-dir>` and says how the run goes on the error output. | The repository's token, an engine, and a `<report-dir>` that does not exist or is empty. |
| `sauron validate <path>` | Checks the feature files before anything runs: `OK`, or `INVALID` and one line per problem. | An engine: `--engine`, else the configuration's `default: true`, else the only engine configured. No credentials, no call to a Git host or engine. It launches every declared plugin, so their binaries must be there. |
| `sauron show vocabulary` | Prints the sentences, placeholder types and dynamic values scenarios may use, as JSON or YAML, on the standard output. | An engine: `--engine`, else the configuration's `default: true`, else the only engine configured. No credentials. |
| `sauron export vocabulary [path]` | Writes the same document to `path`, or to the standard output when you give none. | The same as `show vocabulary`. |
| `sauron version` | Prints the name, version and commit. | Nothing: it loads no configuration. |
| `sauron completion bash\|fish\|powershell\|zsh` | Prints the autocompletion script for that shell. | Nothing. |
| `sauron help [command]` | Shows the help of `sauron` or of one command, as `--help` does. | Nothing. |

```sh
sauron --config sauron.yaml
sauron run --config sauron.yaml --parameter base=<server URL> --concurrency 4 download.feature <report-dir>
sauron validate --config sauron.yaml download.feature
sauron show vocabulary --config sauron.yaml --engine ci --format yaml
```

Every command but `version` loads the configuration once, before anything else starts. When you give a bad `--config`, override or value, you get one error line on the standard error, and the command exits with status 2 (see [Exit status](#exit-status)).

You check your steps against the [Language reference](@/use/language-reference.md): `validate` reports a step that no sentence matches, and `run` refuses a collection that has one.

The commands are the subject of four features: {{ <ref id="FEAT-01" /> }} and {{ <ref id="FEAT-02" /> }} for `run`, {{ <ref id="FEAT-03" /> }} for `validate` and {{ <ref id="FEAT-04" /> }} for the vocabulary. A first walk through them is [Getting started](@/use/getting-started.md).

The settings each command reads are in [Configuration reference](@/use/configuration.md).

## Commands and flags {#commands-and-flags}

{% raw %}
- `sauron` serves the web app: see [The web app](@/use/commands.md#the-web-app). It takes no `--parameter`, no `--concurrency` and no argument: an execution made in the web app gives both.
- `sauron run <path> <report-dir>` runs the scenarios of one feature file or collection (see [Units of test](@/use/writing-scenarios.md#units-of-test)) and writes their report to `<report-dir>` (see [Report directory](@/use/report-and-telemetry.md#report-directory)). It checks the collection first, as `validate` does, and refuses an invalid one before anything starts: it prints the verdict on the error output and exits with status 1.
  - **The error output** carries one plain line per event that matters, with no colour and no table. The first line says the run started: `sauron: RUNNING  3 scenarios in 1 feature`. A line follows each finished scenario: its outcome in capitals, its name, its location (`<file>:<line>`), how many scenarios have finished out of how many there are, and how long it took (`PASSED     Open a merge request  merge_request.feature:3  1/3  12.4s`). A line follows when the run starts draining and when it is cancelled: `sauron: DRAINING  1 running, 2/3 finished, 31.2s`, and `sauron: CANCELLING` in the same form. After `--refresh` of silence, a heartbeat of the same form says how the run is doing, so a long wait never leaves the log silent; its first word is the run's state: `DRAINING`, `CANCELLING`, `RUNNING` while a scenario runs, and `WAITING` while none does.
  - **The output** carries, once the run has ended, the totals and how long it took: `sauron: FAILED  2 passed, 1 failed  1m5s`, where the first word is the run's state (`PASSED`, `FAILED`, `ERRORED` or `CANCELLED`) and the counts of errored, skipped and cancelled scenarios follow when they are not zero. Then `Report: <report-dir>`. A run that fails as a whole prints what ran, then fails; it prints nothing on the output when the run never started.
  - A script reads the report's `overview.yaml`, never these lines. It exits with status 1 when a feature file did not pass.
  - `--refresh <duration>` (default `1m0s`) is the longest silence on the error output before the heartbeat. It must be greater than zero: `--refresh must be greater than zero`.
  - `--concurrency <n>` (default 1) is the most scenarios that run at once, at least 1 and at most the machine's logical CPUs. A value outside that range fails the command before anything starts: `config: invalid: concurrency 0: at least 1`, `config: invalid: concurrency 9999: at most 12 on this machine` (the number is the machine's). It is a flag of the run: no configuration key sets it.
  - `--parameter name=value` (repeatable) sets a test parameter, read in a scenario as a dynamic value; it wins over the `SAURON_PARAMETER_<NAME>` variable of the same name.
  - `<report-dir>` is required and may not be empty: `<report-dir> is empty: every run writes a report`.
- `sauron validate <path>` checks the feature files of one feature file or collection before anything runs. It prints, on the output, the state word, `OK` or `INVALID`, then one line per problem: `<path>:<line> <TYPE> <reason>`, or `<path> <TYPE> <reason>` when the problem has no line. It calls no Git host or engine and needs no credentials, but it launches every declared plugin to read its sentences and the schema of its settings, and checks the settings against that schema as `run` does, without credentials: a required sensitive setting may be absent (see [`plugins`](@/use/configuration.md#configuration)). It never calls `Configure`, and the plugin binaries must be there. The problem types are:
  - `SYNTAX`: a file that does not parse;
  - `GROUP`: a scenario's group tags that are wrong: a scenario in two groups, or a group name that is not valid;
  - `UNDEFINED-STEP`: a step no sentence matches (`a.feature:6 UNDEFINED-STEP no sentence matches "something nobody defined"`);
  - `UNSUPPORTED-STEP`: a Git-only step, when the engine (the default one, or `--engine`) is not the repository's own CI, and the step `the workflow is started on the merge request` when it is GitHub's own CI;
  - `INVALID-VALUE`: a literal value that its placeholder's type refuses, whatever the type (built-in or [custom](@/use/writing-scenarios.md#custom-placeholders), in Sauron's sentences or a plugin's), with the message the step would fail with when it runs (`merge_request.feature:2 INVALID-VALUE validate: line 2: scenario "y": "deploy to \"Prod\"": {environment} "Prod": does not match ^[a-z]+$`). A value holding a dynamic value (`{{ }}`) is not checked.

  Each file's path and reason are masked as the error output is (see [Telemetry](@/use/report-and-telemetry.md#telemetry)), so a secret in a step or a folder name reads `***`. A reason is one line. A problem a step shares with the other rows of its scenario outline is reported once. It exits with status 1 when a file is invalid. A path that cannot be read fails it too, and so does a plugin that does not start, whose sentence names a type the configuration does not define (`plugin "<p>": sentence "<s>": runtime: "<s>": {<name>} is not a type the configuration defines`), or whose settings its schema refuses (`plugin "<p>": settings: <path>: <reason>`).
- `sauron show vocabulary` prints what scenarios can be written with the configured repository, engine and plugins, on the standard output: see [The vocabulary](@/use/commands.md#the-vocabulary). `sauron export vocabulary [path]` writes the same document to `path`, or to the standard output without one; a folder that does not exist is not created, and when the document cannot be encoded nothing is written. Neither needs credentials, and neither checks the plugins' settings nor sends them. `--format json|yaml` (`json` by default) chooses the format; any other value is refused before anything starts: `unknown format "html": use json or yaml`.
- `sauron version` prints the name, version and commit: `sauron 0.0.1-SNAPSHOT (<commit>)`. A build without ldflags is `sauron dev (none)`.

| Flag | `sauron` | `run` | `validate` | `show vocabulary` | `export vocabulary` |
|---|---|---|---|---|---|
| `--config <file>`, `--set key=value` (repeatable), `--engine <name>` | yes | yes | yes | yes | yes |
| `--repository-kind` | yes | yes | no: rejected as unknown | yes | yes |
| `--repository-url`, `--repository-token` | yes | yes | no: rejected as unknown | no: rejected as unknown | no: rejected as unknown |
| `--parameter name=value` (repeatable) | no: rejected as unknown | yes | no: rejected as unknown | no: rejected as unknown | no: rejected as unknown |
| `--concurrency <n>` | no: rejected as unknown | yes | no: rejected as unknown | no: rejected as unknown | no: rejected as unknown |
| `--refresh <duration>` | no: rejected as unknown | yes | no: rejected as unknown | no: rejected as unknown | no: rejected as unknown |
| `--format json\|yaml` | no: rejected as unknown | no: rejected as unknown | no: rejected as unknown | yes | yes |
| `<path>`, the first argument | no | required | required | no | optional |
| `<report-dir>`, the second argument | no | required | no | no | no |
{% endraw %}

## Exit status {#exit-status}

Every command ends with one of four statuses:

| Status | Meaning |
|---|---|
| `0` | It succeeded. |
| `1` | The command ran and failed: a scenario failed, a feature file is `INVALID` in `validate` or in the check `run` makes first, a plugin did not start, or any other failure once the command started. |
| `2` | The command line or the configuration was refused before anything ran: a flag or argument the command refuses, an unknown command, `--refresh` that is not greater than zero, an empty `<report-dir>`, a `--format` the command does not know, a configuration that does not load. |
| `130` | A signal ended it. It wins over the three others: a run drained by a signal exits 130 even when every scenario that finished passed, and the web app, stopped by any signal, exits 130 too. |

The error line is on the error output, as `Error: <message>`.

## Signals {#signals}

A first signal does one of three things, by what the command is doing.

- **`run`, while its scenarios run.** The first SIGINT drains the run: no further scenario starts, those waiting or not yet started are skipped (outcome `SKIPPED`, reason drained), and those running finish their steps and clean up. A SIGTERM, or a second SIGINT, cancels the run: scenarios that have not started are skipped (reason cancelled, or drained when a drain reached them first), and the step running in each scenario fails, which still cleans up. The next signal ends the process.
- **The web app, while it serves.** The first SIGINT or SIGTERM refuses new executions and cancels every unfinished execution, with no drain: its running step fails and its cleanup runs. The web app waits for them and exits. A second signal ends the wait, and the command prints `Error: serve: context canceled`. A third signal ends the process at once. After the first signal the web app waits as long as the executions take to clean up; after the second it stops within 15 seconds.
- **Anywhere else:** `validate`, the vocabulary commands, and `run` or the web app while they start or stop. The first signal cancels the command, and the second ends the process.

Whenever a signal ends the process, or Sauron exits while a step is still stopping, every step's program still running, and every program it started, is killed first: none outlives Sauron. A plugin's process is not covered by this. Every exit caused by a signal has status 130, SIGTERM included.

## The vocabulary {#the-vocabulary}

{% raw %}
`sauron show vocabulary` and `sauron export vocabulary [path]` show what scenarios can be written with the configuration: the sentences, every placeholder type and the dynamic values. The web app shows the same on its Vocabulary pages.

- **What it holds:**
  - the sentences usable with the configured repository and engine: the Git-only sentences are left out when the engine is not the repository's own CI, `the workflow is started on the merge request` also when it is GitHub's own CI, and every declared plugin's sentences are added;
  - every built-in placeholder type, used or not, and the configuration's custom types;
  - every field a dynamic value may read.
- **The engine:** it needs one: `--engine`, else the configuration's `default: true`, else the only engine configured; with none it fails with `vocabulary: the vocabulary depends on the engine; set --engine`. `--repository-kind` overrides the repository's kind.
- **Credentials:** it calls no Git host or engine, needs none, and has no `--repository-url` or `--repository-token`: a repository in the configuration with no token loads all the same.
- **Plugins:** it launches them and reads their sentences only: it neither checks their settings nor reads a `SAURON_PLUGIN_*` variable, and sends no settings, so a setting a plugin would refuse, or a stale variable, does not stop it.
- **Outputs**, by `--format` (default `json`): the [document](@/use/language-reference.md#the-vocabulary-document), in JSON or YAML, indented by two spaces, on the standard output or, with `export` and a path, written to that file. The file is written once the document is encoded, so a failure leaves none behind.
{% endraw %}

## The web app {#the-web-app}

`sauron` with no command loads the configuration, starts the web app and prints its address on the output:

```text
http://127.0.0.1:<port>/?token=<token>
```

- **Where it listens.** On the loopback interface only, on a free port. The token is new at each start.
- **The token.** Open the printed address in a browser. The first request swaps the token for a cookie that is scoped to that port, and removes it from the address bar and the history. The token stays valid while the process lives, and the API refuses a request that has no cookie.
- **Who may ask.** The server answers only to the names `127.0.0.1` and `localhost` with its port, and refuses a request that comes from another site's page. The pages load nothing from another host.
- **What it needs.** The same as `run` takes from the configuration: the repository's token and an engine. It takes the parameters of an execution from the execution's own request, never from the environment.
- **How it stops.** On a signal, as [Signals](#signals) says.

The pages:

- **Executions** lists the executions live, with the choice to stop one or delete one.
- **A new execution** takes the feature files and the configuration of the execution, and validates them before the execution is created.
- **An execution** shows its features and scenarios live, and lets you cancel it.
- **A feature** and **a scenario** show their steps and outcome, live.
- **Logs** and **traces** show a scenario's log lines and its trace, and refresh while the scenario waits or runs.
- **The vocabulary** lists the sentences, and **the vocabulary types** the placeholder types and dynamic values.
- **The configuration** shows the configuration the app runs on, with a sensitive value drawn `****`.
- **The plugins** shows each declared plugin.

The app's container is described under [Web app](@/concepts/architecture/containers.md).
