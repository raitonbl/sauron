+++
title = "Commands"
description = "The commands of the sauron binary: what each needs, its synopsis and options, its exit status, how it stops on a signal, and what the vocabulary commands print."
weight = 20

[extra]
kind = "reference"
audience = ["operator"]
+++


`sauron serve` starts the web app; `sauron` with no command prints its help. You give `check` a project of Sauron's home with `-p` or a folder or feature file with `-d`, and `run` a project of the home with `-p`, a folder or feature file with `-d`, or a Git URI with `--git`; you pass `--config` and `--engine` the same way to every command that loads the configuration on its own (`serve`, `mcp`, `check -d`, `run -d` and `--git`). `--home` names [Sauron's home](@/reference/configuration.md#home) over `SAURON_HOME` on every command that loads the configuration. A flag a command does not list is refused as unknown, and the error names the commands that take it: `unknown flag: --port: sauron check does not take it; sauron mcp, sauron serve does`. `help` shows the help of `sauron` or of one command, as `--help` does, and needs nothing.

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

`get`, `describe`, `logs` and `config view` ask the Sauron that `sauron serve` started, through its [web API](@/concepts/web-app.md#the-api): at `--server`, or on `127.0.0.1` at the port [`web.port`](@/reference/configuration.md#web) names. `--server` takes only `http://127.0.0.1:<port>` or `http://localhost:<port>`. A server that does not answer fails the command with status 69: `cannot reach Sauron at http://127.0.0.1:7878 (connection refused).`, then how to start one. What they print, they read from the API, so it is what the web app shows.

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

**`-w` watches.** `get projects`, `executions`, `features`, `scenarios` and `groups` take `-w`: the list is printed, then printed again each time the server sends an event of what it lists, until Ctrl+C, which exits with status 130. On a terminal each print replaces the last; elsewhere a blank line separates them. A server that stops answering ends the watch with status 69.

```sh
sauron get executions -p cli-features
sauron get scenarios -e release-check -l group=gitlab,status=failed -o name
sauron get groups -e release-check -w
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

### sauron logs {#sauron-logs}

{{ <commands path="sauron logs" /> }}

`sauron logs -e <execution>` prints the log lines of an execution's scenarios, oldest first, each with its time; the lines are masked as every output is. With more than one scenario, each one's lines come after a line `==> <file>: <scenario> <==`. `-t` and `-l` (`group=`, `tag=`, `status=`, `feature=`) narrow the scenarios, and one that keeps none fails with status 1; `--tail <n>` keeps the last `n` lines of each.

`-f` then follows the execution until it ends: a scenario that starts or ends prints a line, and each new log line prints as it comes. Ctrl+C stops following and leaves the execution running, with status 130.

```text
$ sauron logs -e release-check -t "pipelines/release.feature:A failed test blocks the release" --tail 2
14:05:47  gitlab: job "test" finished: SUCCEEDED
14:05:48  step 4 failed: expected FAILED, got SUCCEEDED
$ sauron logs -e release-check -f
14:06:02  [release]  started   "Release notes are generated"
14:06:30  [<none>]  passed    "Merge train runs in order"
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

## sauron retry execution {#sauron-retry}

{{ <commands path="sauron retry execution" /> }}

`sauron retry execution <name>` runs a finished execution again, as the web app's [Retry](@/concepts/web-app.md#retrying-an-execution) does, as a new execution: the old one stays in the history. An execution that has not ended is refused with status 1. It runs like [`run -p`](#sauron-run): through the running Sauron, or, with none answering, in its own process, which keeps it in the home.

- **The scenarios** are the ones the execution selected. One the project no longer has is dropped, and a line says which: `1 scenario no longer exists and was dropped: release.feature, "Release notes are posted to the team channel".` When none is left, the command fails with status 1. `-l` narrows them by `tag=`, `group=`, `feature=` and `status=`, which reads how each ended in the execution; `status=failed` keeps the scenarios that failed or errored.
- **The parameter values** are the ones the execution was given, as the web app's Retry fills them, so a value a preset gave is not resent and the preset still applies; `--set` changes one, and `--preset` names a preset for the scenarios with none of their own.
- **The maximum concurrency** is the execution's unless `--max-concurrency` is given.
- **The name** is `--name`, else the execution's with `-retry-1`, `-retry-2`…, the first no kept execution of the project has.

It prints as `run` does, its first line saying what it copied, and exits the same way; `--dry-run` and `--report` work as for `run`. `-p` is needed only when two projects have an execution of that name.

```text
$ sauron retry execution nightly-deploy --name nightly-deploy-2
nightly-deploy-2: same scope and parameters as nightly-deploy, 26 scenarios in 4 groups
✓ PASSED    26 passed in 20m05s
$ sauron retry execution nightly-deploy --name nightly-failed -l status=failed
nightly-failed: 3 scenarios in 2 groups
✓ PASSED    3 passed in 7m41s
```

## sauron run {#sauron-run}

{{ <commands path="sauron run" /> }}

Needs: the repository's token, an engine, and `--name`. `--report`, when given, names a folder that does not exist or is empty.

`sauron run` runs the scenarios of one [project](@/concepts/units-of-test.md) and returns when they end. The project comes from one of three places, and exactly one is given, else the command fails with status 64 (`give one of -p <project>, -d <directory> or --git <uri>`):
- **`-p <project>`**, a project of Sauron's home. When a Sauron answers at `--server` (see [Reading a running Sauron](#reads)), the command asks it to run the execution, as the web app's New execution does, and follows it; the execution shows in the web app as it runs. When none answers, the command runs it in its own process and keeps it in the home all the same, where the server lists it once it starts. Only one process writes to the home at a time ([Sauron home](#sauron-home)). With `-p`, the configuration is the running Sauron's, or the home's: `--config` and `--engine` are refused.
- **`-d <directory>`**, a project folder, or one feature file, anywhere on disk. The command runs it in its own process and keeps nothing in the home.
- **`--git <uri>`**, a Git repository, at `--ref` (`main` by default) and from the folder `--path` (the repository's root by default). It is fetched with the git installed on the machine, so its credential helpers and SSH configuration apply: Sauron holds no credential, and the URI is refused by the rules of [Adding a project](@/concepts/projects.md#adding-a-project). When a Git project with that URI and path is already in the home, the command fetches its clone and runs in a worktree of its own; otherwise it clones into a temporary folder, removed after the run. Like `-d`, it keeps nothing in the home, and a failure of git is reported as `git: <its error>`, masked.

It checks the project first, as `check` does, and refuses an invalid one before anything starts: it prints the verdict on the error output and exits with status 1. The run then gives each parameter its value: the one `--set` gives, else the scenario's own preset's, else the preset `--preset` names, else the values file's, else its default ([the project's files](@/reference/configuration.md#project-files)), and checks every parameter its scenarios use before any scenario starts. One failure or more is one line, and the command exits with status 1: `the run cannot start: parameters.retries: not an integer; parameters.version: needs a value`.

**Which scenarios.** Without `-t` or `-l`, every scenario runs.
- `-t <path>[:<scenario>]`, repeatable, takes a folder of the project, a feature file, or a feature file and a scenario's name after the colon: `-t pipelines/`, `-t pipelines/release.feature`, `-t "pipelines/release.feature:Tag starts the release workflow"`. Paths are inside the project and `/` separated, and a name is used, not a line, so the command still works after the file is edited. An entry that names no file, or no scenario of its file, fails the command with status 1 before anything starts: `-t "pipelines/relase.feature": no feature file of the project is there`.
- `-l <key>=<value>,...` keeps the scenarios with every label given: `tag=` a tag, with or without its `@`, `group=` the [group](@/concepts/units-of-test.md), `feature=` the feature file's path. A selection that keeps no scenario fails with status 1.
- `--dry-run` checks the project and prints what would run, by group, then `Nothing was started: --dry-run.`; it starts nothing.

**With what.** `--set <name>=<value>`, repeatable, gives a parameter its value; `--preset <name>` fills the parameters of every scenario that names no preset of its own from that [preset](@/concepts/units-of-test.md#presets), and a name no preset file of the project holds is refused before anything starts. `--max-concurrency <n>` is the most scenarios that run at once, at least 1 and at most the machine's logical CPUs. `--name <name>` names the execution: with `-p`, it is unique among the project's executions, and a [commit message](@/reference/configuration.md#repository) may hold it as `.Execution.Name`.

**What it prints.** First what runs: `release-check: 9 scenarios in 2 groups`. While it runs, on a terminal, one line per group, redrawn in place, as [`get groups`](#sauron-get) shows them. When it ends, one row per group, a table of the scenarios that failed or errored with the step and the reason, then the result line and where the report is:

```text
release-check: 9 scenarios in 2 groups
NAME      MODE    STATUS   PASSED   FAILED   DURATION
release   queue   FAILED   5        1        21m47s
<none>    pool    PASSED   3        0        9m2s
NAME                               GROUP     STEP   REASON
A failed test blocks the release   release   4      expected job "test" status FAILED, got SUCCEEDED
✗ FAILED    8 passed, 1 failed in 21m47s
Report: ./report
```

`-v` prints instead a row for each scenario as it ends, its group, its status and how long it took; `-q` prints nothing, and the exit status is the answer: 0 when every scenario passed, 1 when one failed, 2 when the run errored and 3 when it was stopped ([Exit status](#exit-status)). A script reads the report's `overview.yaml`, never these lines.

**The report.** Every run writes its [report](@/reference/report-directory.md#report-directory). `--report <directory>` keeps a copy there, and the command fails with status 2 before anything starts when the folder cannot be written or is not empty (`cannot write the report to /etc/report: permission denied; nothing was started`). Without it, a run of `-p` keeps its report in the home, with the execution, and prints where; a run of `-d` or `--git` writes it to a temporary folder, removed once the run ends, and says `No report was kept: add --report <directory> to keep one.`

**Ctrl+C stops the execution** as the web app's Stop does, and the command follows it until it ends: `Stopping: 2 running scenarios stopped, 2 did not start.`, then how it ended. A second signal ends the command; a server it asked finishes the stop on its own ([Signals](#signals)).

```sh
sauron run -p cli-features --name release-check -l tag=release --set version=0.1.0 --report ./report
sauron run -d ./ci/features --name pipelines -t pipelines/ --max-concurrency 4
sauron run --config sauron.yaml --git https://git.example.com/team/specs.git --ref v1.2 --path smoke --name specs -t merge_request.feature:Open
```

### Sauron home: one writer {#sauron-home}

The server, and a run of `-p` or a `retry` in its own process, each hold Sauron's home for as long as they write to it, with a lock file in the home that names the process (`sauron.lock`). A lock whose process has ended is free. `sauron serve` started while a run holds the home fails at once with status 2: ``Sauron home is in use by `sauron run` (pid 4242)``. A run of `-p` that finds no server answering and the home held fails with status 69, and names the process that holds it.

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
| `1` | The execution failed, a feature file is `INVALID` in `check` or in the check `run` makes first, or the command was refused for what it names: a scenario, a preset or a parameter value the project refuses, a name nothing holds, an execution still running, a Sauron server already running for `mcp`. |
| `2` | The execution errored, or Sauron could not do the command's work: a configuration that does not load, a plugin that did not start, an output or a `--report` folder that cannot be written, a home another process holds when `serve` starts. |
| `3` | The execution was cancelled, a signal's cancel included, even when every scenario that finished passed. |
| `64` | The command was written wrong and refused before anything ran: an unknown command or flag, a flag or argument the command refuses, a missing `--name`, more than one of `-p`, `-d` and `--git`, a `--format` the command does not know, a `--server` that is not an address of Sauron's, a question `remove` or `stop` cannot ask. |
| `69` | The Sauron server the command needs could not be reached, or, for `run -p`, none answers and another process holds the home. |
| `130` | A signal ended a command that runs no execution: the web app, `mcp`, `check`, the vocabulary commands, or `run` while it starts or stops. |

The error line is on the error output, as `Error: <message>`.

## Signals {#signals}

A first signal does one of two things, by what the command is doing.

- **The web app, while it serves.** The first SIGINT or SIGTERM refuses new executions and cancels every unfinished execution: its running step fails and its cleanup runs. The web app waits for them and exits. A second signal ends the wait, and the command prints `Error: serve: context canceled`. A third signal ends the process at once. After the first signal the web app waits as long as the executions take to clean up; after the second it stops within 15 seconds.
- **Anywhere else, `run` included.** The first SIGINT or SIGTERM cancels the command. A run that is under way is stopped, as the web app's Stop does: scenarios that have not started never run (outcome `CANCELLED`), and the step running in each scenario fails, which still cleans up; the run ends cancelled and exits with status 3. When a server runs the execution, the command asks it to stop and follows it until it ends. The second signal ends the process, and a server finishes the stop on its own.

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
