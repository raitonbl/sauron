+++
title = "Commands"
description = "The commands of the sauron binary: what each needs, its synopsis and options, its exit status, how it stops on a signal, and what the vocabulary commands print."
weight = 20

[extra]
kind = "reference"
audience = ["operator"]
+++


`sauron serve` starts the web app; `sauron` with no command prints its help. You give `check` a project of Sauron's home with `-p` or a folder or feature file with `-d`, and `run` one path or, with `--type git`, one Git URI, and you pass `--config`, `--set` and `--engine` the same way to every command that loads the configuration. `--home` names [Sauron's home](@/reference/configuration.md#home) over `SAURON_HOME` on every command that loads the configuration. A flag a command does not list is refused as unknown, and the error names the commands that take it: `unknown flag: --port: sauron validate does not take it; sauron mcp, sauron serve does`. `help` shows the help of `sauron` or of one command, as `--help` does, and needs nothing.

## Commands {#commands-and-flags}

{{ <commands part="index" /> }}

## sauron serve {#sauron-serve}

{{ <commands path="sauron serve" /> }}

Needs: the repository's token, and an engine.

`sauron serve` serves the web app: see [Web app](@/concepts/web-app.md). It prints the web app's address and, once the server listens, opens it in the default browser; `--no-browser` only prints it. When the browser cannot be opened, it logs a warning and keeps running. `--port` names the port of `127.0.0.1` it listens on, over [`web.port`](@/reference/configuration.md#web); without either it is 7878. It takes no `--parameter`, no `--concurrency` and no argument: an execution made in the web app gives both.

```sh
sauron serve --config sauron.yaml
```

## Reading a running Sauron {#reads}

`get`, `describe` and `config view` ask the Sauron that `sauron serve` started, through its [web API](@/concepts/web-app.md#the-api): at `--server`, or on `127.0.0.1` at the port [`web.port`](@/reference/configuration.md#web) names. `--server` takes only `http://127.0.0.1:<port>` or `http://localhost:<port>`. A server that does not answer fails the command with status 69: `cannot reach Sauron at http://127.0.0.1:7878 (connection refused).`, then how to start one. What they print, they read from the API, so it is what the web app shows.

- **`-o`** chooses the output. `table`, the default, has a header row in capitals and aligned columns three spaces apart, no border, and `<none>` in an empty cell; `wide` adds the columns a table leaves out; `name` prints one `<kind>/<name>` per line, for a pipe or a loop; `json` and `yaml` print the web API's own representation of what the table lists. A state is shown as a symbol and a word, with `COMPLETE` as `PASSED` and `STOPPED` as `CANCELLED`, as the web app shows them; colour is added only on a terminal, and never with `--no-color` or `NO_COLOR`.
- **`-q`** prints nothing but errors, and **`-v`** prints the server it asks on the error output.
- **`-p <project>`** is a project by its name in [Sauron's home](@/reference/configuration.md#home). **`-e <execution>`** is an execution by its name, or its id; with no `-p` every project is searched, and a name two projects hold fails with status 1 and lists them: `execution "smoke" is in more than one project: cli/smoke, sandbox/smoke; name one with -p`. A name nothing holds fails with status 1.
- **`-l key=value,..`** keeps the rows that match every entry, letter case aside; each command names its keys, and another key is refused with status 64. **`-t path[:scenario]`**, repeatable, keeps a feature file or a folder of the project and, with a name, one scenario.

### sauron get {#sauron-get}

{{ <commands path="sauron get projects" /> }}

{{ <commands path="sauron get executions" /> }}

{{ <commands path="sauron get features" /> }}

{{ <commands path="sauron get scenarios" /> }}

{{ <commands path="sauron get groups" /> }}

{{ <commands path="sauron get presets" /> }}

{{ <commands path="sauron get plugins" /> }}

`get` lists one kind of thing, one row each; each kind has a short name: `proj`, `ex`, `ft`, `sc`, `grp`, `ps`, `pl`. `get executions` lists the newest first, and shows the project when no `-p` is given. `get scenarios` lists an execution's scenarios with their group and their order in it, and `get groups` shows each group as the web app's queue does: its mode (`queue` for a named group, which runs one scenario at a time in order, `pool` for the scenarios in none, shown as `<none>`), its state, how many finished, the one running now and the next. `get groups` prints `table`, `wide` or `name` only.

```sh
sauron get executions -p cli-features
sauron get scenarios -e release-check -l group=gitlab,status=failed -o name
```

### sauron describe {#sauron-describe}

{{ <commands path="sauron describe project" /> }}

{{ <commands path="sauron describe execution" /> }}

{{ <commands path="sauron describe scenario" /> }}

{{ <commands path="sauron describe preset" /> }}

{{ <commands path="sauron describe plugin" /> }}

`describe` shows one thing in full, as labelled lines in the order of the web app's detail page, then a table for what it holds: an execution's groups, a scenario's steps as written with their state, duration and error, a preset's values and the scenarios its tag reaches, a plugin's settings. A secret setting shows `<sensitive>`, never its value. `-o json` or `-o yaml` prints the web API's representation instead. A scenario is named by its name or its id; two scenarios of one name fail with status 1 and list their ids.

```sh
sauron describe execution release-check
sauron describe scenario "New push cancels the old pipeline" -e release-check
```

### sauron config view {#sauron-config-view}

{{ <commands path="sauron config view" /> }}

`config view` prints the configuration the running Sauron was started with, one key per line, as the web app's Configuration page shows it; a secret key shows `<sensitive>`. When no Sauron answers, it prints the configuration this machine loads, and says so on the error output.

## Acting on a running Sauron {#actions}

`add`, `remove` and `stop` act through the running Sauron's web API, as its web app does, and with the same rules. Each prints one line of what it did, `<kind>/<name> <done>`, such as `project/cli-features added`.

### sauron add project {#sauron-add-project}

{{ <commands path="sauron add project" /> }}

`sauron add project <name> <uri>` clones a Git project into Sauron's home, at `--ref` (`main` by default) and from the folder `--path` (the repository's root by default), as [Adding a project](@/concepts/projects.md#adding-a-project) says, then checks it as `check -p` does and prints the verdict: `Checked 5 files: OK, 27 scenarios`. An invalid project is added all the same, and the line says to run `sauron check -p <name>`. Git access uses what the machine already has; the command never asks for a token, and a URI with a user or a password in it is refused.

### sauron remove {#sauron-remove}

{{ <commands path="sauron remove project" /> }}

{{ <commands path="sauron remove execution" /> }}

`sauron remove project <name>` removes a project and its executions from Sauron's home: a Git project's clone, or a local project's folder, which it says it deletes. It is refused, with status 1, while one of the project's executions has not ended, and the error names the command that stops it: `Stop it first: sauron stop execution release-check -p cli-features`. `sauron remove execution <name>` removes a finished execution, its record and its report; an execution that has not ended is refused the same way.

### sauron stop execution {#sauron-stop-execution}

{{ <commands path="sauron stop execution" /> }}

`sauron stop execution <name>` stops an execution as the web app's Stop does: its running steps fail and clean up, and its scenarios not started never run. It returns once the server has the request, with `execution/<name> stopping`. An execution that has ended is refused with status 1: `execution smoke already ended: PASSED`.

**They ask first.** `remove` and `stop` say what will happen, on the error output, and ask for the name to be typed: `Type the project name to confirm:`. Another answer changes nothing and exits with status 1. `-y` acts without asking. When the input is not a terminal, as in a script, the command is refused with status 64 unless `-y` is given.

## sauron run {#sauron-run}

{{ <commands path="sauron run" /> }}

Needs: the repository's token, an engine, and, when one is given, a `<report-dir>` that does not exist or is empty.

`sauron run [--type local|git] <path|uri> [<report-dir>]` runs the scenarios of one feature file or [project](@/concepts/units-of-test.md) (a folder, or a Git repository with `--type git`) and writes their report to `<report-dir>`, or, without one, to a folder it makes (see [Report directory](@/reference/report-directory.md)). It checks the project first, as `check` does, and refuses an invalid one before anything starts: it prints the verdict on the error output and exits with status 1. A project's run then reads its [index and values files](@/reference/configuration.md#project-files), gives each parameter with no value the scenario's preset's value, else the values file's, else its default, and checks every parameter its scenarios use before any scenario starts; one failure or more is one line, and the command exits with status 1: `the run cannot start: parameters.retries: not an integer; parameters.version: needs a value`, the parameters in name order. A feature file's run reads no index, so its parameters are strings with no default.
- **The error output** carries one plain line per event that matters, with no colour and no table. The first line says the run started: `sauron: RUNNING  3 scenarios in 1 feature`. A line follows each finished scenario: its outcome in capitals, its name, its location (`<file>:<line>`), how many scenarios have finished out of how many there are, and how long it took (`PASSED     Open a merge request  merge_request.feature:3  1/3  12.4s`). A line follows when the run is cancelled: `sauron: CANCELLING  1 running, 2/3 finished, 31.2s`. After `--refresh` of silence, a heartbeat of the same form says how the run is doing, so a long wait never leaves the log silent; its first word is the run's state: `CANCELLING` once the run is cancelled, and `RUNNING` otherwise.
- **The output** carries, once the run has ended, the totals and how long it took: `sauron: FAILED  2 passed, 1 failed  1m5s`, where the first word is the run's state (`COMPLETE`, `FAILED`, `ERRORED` or `STOPPED`) and the counts of errored, skipped and cancelled scenarios follow when they are not zero. Then `Execution: <id>`, the run's id, and `Report: <report-dir>`. A run that fails as a whole prints what ran, then fails; it prints nothing on the output when the run never started.
- A script reads the report's `overview.yaml`, never these lines. The command exits with the run's outcome: 0 when every scenario passed, 1 when one failed, 2 when the run errored and 3 when it was cancelled ([Exit status](#exit-status)).
- `--ref <ref>` (with `--type git` only) is the branch, tag or commit to run: the ref of the added project when one is reused (below), else `main`. What a ref may not hold is in [Adding a project](@/concepts/projects.md#adding-a-project).
- `--sub-path <sub-path>` (with `--type git` only) is the folder of the repository that holds the project, `/` separated and relative ([Adding a project](@/concepts/projects.md#adding-a-project) says what is refused). Without it, the project is the repository's root.
- `--scenario <entry>` (repeatable) selects what runs: `<file>.feature` runs that whole file, and `<file>.feature:<name>` runs the scenarios of that file called `<name>`, every match. The entry is split at its first `.feature:`, and the file is its path in the project, `/` separated: `a.feature` directly in it, `sub/a.feature` one folder down; a bare name names only the file at the root. An entry whose file holds `\`, more than one `/`, or a `.` or `..` segment (`sub\a.feature`, `a/b/c.feature`, `../x.feature`) is refused with status 64. Without `--scenario`, every scenario runs. An entry that names no feature file or no scenario fails the command with status 1 (`--scenario "a.feature:X": no scenario named "X" in a.feature`); with a `.feature` path, an entry may name only that file.
- **A Git project** is fetched with the git installed on the machine, so its credential helpers and SSH configuration apply: Sauron holds no credential, and the URI is refused by the rules of [Adding a project](@/concepts/projects.md#adding-a-project). When a Git project with that URI and sub-path is already added in the web app, the command fetches its clone and runs in a worktree of its own, recording no execution in the web app. Otherwise it clones into a temporary folder, removed after the run. The command never adds a project, and a failure of git is reported as `git: <its error>`, masked.
- `--concurrency <n>` is the most scenarios that run at once, at least 1 and at most the machine's logical CPUs. A value outside that range fails the command before anything starts: `config: invalid: concurrency 0: at least 1`, `config: invalid: concurrency 9999: at most 12 on this machine` (the number is the machine's). It is a flag of the run: no configuration key sets it.
- `--name <name>` names the run, which a [commit message](@/reference/configuration.md#repository) may hold as `.Execution.Name`. Without it the name is the last element of `<path>`'s absolute path, so `sauron run .` takes the current folder's name; for a Git URI, the reused project's name, else the last element of the sub-path, else of the URI's path without `.git`. A bad `--type`, `--refresh` or `--concurrency` is refused before anything starts, naming the flag.
- `<report-dir>` is optional: where the report goes, and what is refused, is in [Report directory](@/reference/report-directory.md#report-directory). Without it, `run` prints `Report: <dir>` on the error output before the run starts, so a run that stops midway has still said where its report is.

```sh
sauron run --config sauron.yaml --parameter base=<server URL> --concurrency 4 download.feature <report-dir>
sauron run --config sauron.yaml download.feature
sauron run --config sauron.yaml --type git --ref v1.2 --sub-path smoke --scenario merge_request.feature:Open https://git.example.com/team/specs.git
```

## sauron check {#sauron-check}

{{ <commands path="sauron check" /> }}

Needs, with `-d`: an engine (see [engines](@/reference/configuration.md#engines)). No credentials, no call to a Git host or engine, and no server. It launches every declared plugin, so their binaries must be there. With `-p`: a running Sauron, which checks a project of its home as its web app does, and with its own configuration.

{% raw %}
`sauron check -d <path>` checks the feature files of one feature file or project in this process, and `sauron check -p <project>` asks the running Sauron to check a project of its home; `-t path[:scenario]`, repeatable, narrows what is checked as `run`'s selection does. Exactly one of `-p` or `-d` is given, else it fails with status 64. Each checks and the project's index, values and preset files, before anything runs. It prints, on the output, the state word, `OK` or `INVALID`, then one line per problem: `<path>:<line> <TYPE> <reason>`, or `<path> <TYPE> <reason>` when the problem has no line. It calls no Git host or engine and needs no credentials, but it launches every declared plugin to read its sentences and the schema of its settings, and checks the settings against that schema as `run` does, without credentials: a required sensitive setting may be absent (see [`plugins`](@/reference/configuration.md#plugins)). It never calls `Configure`, and the plugin binaries must be there. The problem types are:
- `SYNTAX`: a file that does not parse;
- `INVALID-INDEX`: an error of the project's index, `INVALID-VALUES`: an error of its values file, and `INVALID-PRESET`: an error of a preset file, the last two including a value its parameter's type refuses ([the project's files](@/reference/configuration.md#project-files)); each is checked whenever it exists;
- `PRESET`: a scenario's preset tag whose name is not valid ([Presets](@/concepts/units-of-test.md#presets)); a tag that names no preset file of the project is no problem;
- `GROUP`: a scenario's group tags that are wrong: a scenario in two groups, or a group name that is not valid;
- `UNDEFINED-STEP`: a step no sentence matches (`a.feature:6 UNDEFINED-STEP no sentence matches "something nobody defined"`);
- `UNSUPPORTED-STEP`: a Git-only step, when the engine (the default one, or `--engine`) is not the repository's own CI, and the step `the workflow is started on the merge request` when it is GitHub's own CI;
- `INVALID-VALUE`: a literal value that its placeholder's type refuses, whatever the type (built-in or [custom](@/reference/language.md#custom-placeholders), in Sauron's sentences or a plugin's), with the message the step would fail with when it runs (`merge_request.feature:2 INVALID-VALUE validate: line 2: scenario "y": "deploy to \"Prod\"": {environment} "Prod": does not match ^[a-z]+$`). A value holding a dynamic value (`{{ }}`) is not checked.

Each file's path and reason are masked as the error output is (see [What is masked](@/reference/telemetry.md#what-is-masked)), so a secret in a step or a folder name reads `***`. A reason is one line. A problem a step shares with the other rows of its scenario outline is reported once. It exits with status 1 when a file is invalid. A path that cannot be read fails it too, and so does a plugin that does not start, whose sentence names a type that neither the configuration nor the project defines (`plugin "<p>": sentence "<s>": runtime: "<s>": {<name>} is not a type the configuration defines`), or whose settings its schema refuses (`plugin "<p>": settings: <path>: <reason>`).
{% endraw %}

```sh
sauron check --config sauron.yaml -d download.feature
sauron check -p cli-features
```

## sauron mcp {#sauron-mcp}

{{ <commands path="sauron mcp" /> }}

Needs: the repository's token, and an engine, as `sauron serve` does.

`sauron mcp` serves Sauron's tools to an [AI agent](@/concepts/ai-agents.md) over MCP, on its standard input and output, without the web app; the agent starts it. Its standard output carries only the protocol, and its logs go to the error output. It refuses to start while a Sauron server answers on the port `--port` or [`web.port`](@/reference/configuration.md#web) names, and exits with status 1: `a Sauron server is running; connect your agent to http://127.0.0.1:7878/mcp`. It ends with status 0 when its agent closes its standard input. The executions started through it end with it and are not kept, and it takes no argument.

```sh
sauron mcp --config sauron.yaml
```

## sauron get sentences, types and vocabulary {#sauron-get-vocabulary}

{{ <commands path="sauron get sentences" /> }}

{{ <commands path="sauron get types" /> }}

{{ <commands path="sauron get vocabulary" /> }}

Needs: an engine, as `show vocabulary` does. They read [The vocabulary](#the-vocabulary) in this process, and ask no server. `get sentences` (`sen`) lists the sentences with their keyword and source, filtered by `-l kind=,source=` and `--search`, which keeps the rows whose text or description holds it; `get types` (`ty`) lists the placeholder types. `-o json` or `-o yaml` prints the document's own entries for the rows kept. `get vocabulary` (`voc`) prints the whole [document](@/reference/vocabulary-document.md), the bytes `export vocabulary` writes, and has no table: without `-o json` or `-o yaml` it fails with status 64.

```sh
sauron get sentences --search "merge request"
sauron get vocabulary -o yaml > vocabulary.yaml
```

## sauron show vocabulary {#sauron-show-vocabulary}

{{ <commands path="sauron show vocabulary" /> }}

Needs: an engine, chosen as [engines](@/reference/configuration.md#engines) says. No credentials.

`sauron show vocabulary` prints what scenarios can be written with the configured repository, engine and plugins, on the standard output: see [The vocabulary](#the-vocabulary). `sauron export vocabulary [path]` writes the same document to `path`, or to the standard output without one; a folder that does not exist is not created, and when the document cannot be encoded nothing is written. Neither needs credentials, and neither checks the plugins' settings nor sends them. `--format json|yaml` chooses the format; any other value is refused before anything starts: `unknown format "html": use json or yaml`.

```sh
sauron show vocabulary --config sauron.yaml --engine ci --format yaml
```

## sauron export vocabulary {#sauron-export-vocabulary}

{{ <commands path="sauron export vocabulary" /> }}

Needs: the same as `show vocabulary`.

It writes the document of [The vocabulary](#the-vocabulary).

## sauron export commands {#sauron-export-commands}

{{ <commands path="sauron export commands" /> }}

Its document's JSON Schema is [commands.schema.json](../../api/commands/v1/commands.schema.json).

## sauron export configuration {#sauron-export-configuration}

{{ <commands path="sauron export configuration" /> }}

Its keys are the table of [Configuration](@/reference/configuration.md#configuration), and its document's JSON Schema is [configuration-keys.schema.json](../../api/configuration-keys/v1/configuration-keys.schema.json).

## sauron version {#sauron-version}

{{ <commands path="sauron version" /> }}

Needs: nothing. It loads the configuration only to find the server's port.

`sauron version` prints the version and commit of the command, then those of the Sauron server it reaches at `--server`, else on `127.0.0.1` at the port [`web.port`](@/reference/configuration.md#web) names:

```text
Client:  2.0.0 (<commit>)
Server:  2.0.0 (<commit>)  http://127.0.0.1:7878
```

A server that does not answer, or a configuration that does not load, is the line `Server:  <none>` and the reason, and the command still exits with status 0. A build without ldflags is `dev (none)`. `--server` takes only `http://127.0.0.1:<port>` or `http://localhost:<port>`, the addresses the web app answers on; any other is refused with status 64.

## sauron completion {#sauron-completion}

{{ <commands path="sauron completion" /> }}

Needs: nothing.

Each shell's command is a row of [Commands](#commands-and-flags).

## Exit status {#exit-status}

Every command ends with one of these statuses:

| Status | Meaning |
|---|---|
| `0` | It did its work, or the execution passed. |
| `1` | The execution failed, a feature file is `INVALID` in `check` or in the check `run` makes first, or the command was refused for what it names: a scenario or a parameter value the project refuses, a Sauron server already running for `mcp`. |
| `2` | The execution errored, or Sauron could not do the command's work: a configuration that does not load, a plugin that did not start, an output that cannot be written. |
| `3` | The execution was cancelled, a signal's cancel included, even when every scenario that finished passed. |
| `64` | The command was written wrong and refused before anything ran: an unknown command or flag, a flag or argument the command refuses, `--refresh` that is not greater than zero, a `<report-dir>` given as an empty string, a `--format` the command does not know, a `--server` that is not an address of Sauron's. |
| `69` | The Sauron server the command needs could not be reached. |
| `130` | A signal ended a command that runs no execution: the web app, `mcp`, `check`, the vocabulary commands, or `run` while it starts or stops. |

The error line is on the error output, as `Error: <message>`.

## Signals {#signals}

A first signal does one of two things, by what the command is doing.

- **The web app, while it serves.** The first SIGINT or SIGTERM refuses new executions and cancels every unfinished execution: its running step fails and its cleanup runs. The web app waits for them and exits. A second signal ends the wait, and the command prints `Error: serve: context canceled`. A third signal ends the process at once. After the first signal the web app waits as long as the executions take to clean up; after the second it stops within 15 seconds.
- **Anywhere else, `run` included.** The first SIGINT or SIGTERM cancels the command. A run that is under way is cancelled: scenarios that have not started never run (outcome `CANCELLED`), and the step running in each scenario fails, which still cleans up; the run ends cancelled and exits with status 3. The second signal ends the process.

No signal drains a run. Whenever a signal ends the process, or Sauron exits while a step is still stopping, every step's program still running, and every program it started, is killed first: none outlives Sauron. A plugin's process is not covered by this. A process a signal ends exits with status 130, SIGTERM included.

## The vocabulary {#the-vocabulary}

`sauron show vocabulary` and `sauron export vocabulary [path]` show what scenarios can be written with the configuration: the sentences, every placeholder type and the dynamic values. The web app shows the same on its Vocabulary pages.

- **What it holds:**
  - the sentences usable with the configured repository and engine: the Git-only sentences are left out when the engine is not the repository's own CI, `the workflow is started on the merge request` also when it is GitHub's own CI, and every declared plugin's sentences are added;
  - every built-in placeholder type, used or not, and the configuration's custom types;
  - the dynamic values, listed under [Dynamic values](@/reference/language.md#dynamic-values).
- **The engine:** it needs one, chosen, or refused when there is none, as [engines](@/reference/configuration.md#engines) says. `--repository-kind` overrides the repository's kind.
- **Credentials:** it calls no Git host or engine, needs none, and has no `--repository-url` or `--repository-token`: a repository in the configuration with no token loads all the same.
- **Plugins:** it launches them and reads their sentences only: it neither checks their settings nor reads a `SAURON_PLUGIN_*` variable, and sends no settings, so a setting a plugin would refuse, or a stale variable, does not stop it.
- **Outputs**, by `--format`: the [document](@/reference/vocabulary-document.md), in JSON or YAML, indented by two spaces, on the standard output or, with `export` and a path, written to that file. The file is written once the document is encoded, so a failure leaves none behind.

## What's next

- [Language](@/reference/language.md), the sentences you check your steps against
- {{ <ref id="FEAT-01" /> }}, {{ <ref id="FEAT-02" /> }}, {{ <ref id="FEAT-03" /> }} and {{ <ref id="FEAT-04" /> }}, the features of `run`, `check` and the vocabulary
- [First run](@/tutorials/first-run.md), a first walk through the commands
- [Configuration](@/reference/configuration.md), the settings each command reads
