+++
title = "Language"
description = "Every sentence a scenario can use with GitLab or GitHub and their engines, every placeholder type and every dynamic value, and how a step writes, quotes and fills its values."
weight = 40

[extra]
kind = "reference"
audience = ["operator", "developer"]
+++

A deployment's language is the sentences below for its Git host and engine, plus the sentences of every plugin its configuration declares, and the placeholder types below plus the custom types its configuration defines. A sentence of a plugin can name only a type the configuration defines: a project's types apply only to its parameters. `sauron show vocabulary --config <file>`, with `--engine <name>` when the configuration has no default engine, shows exactly that language (`sauron export vocabulary` writes it to a file, and the web app shows it on its vocabulary pages): its sentences, every placeholder type, and the dynamic values a sentence may read. Plugins and custom types are declared in [Configuration](@/reference/configuration.md#configuration) (`plugins`, `types`), and a plugin's sentences are written as [Build a plugin](@/tutorials/build-a-plugin.md) shows.

The sentences, types and values on this page come from four [vocabulary documents](@/reference/vocabulary-document.md): one for each Git host, GitLab and GitHub, and each of its engines, `ci` (the repository's own CI, the default) and `argo` (Argo Workflows). The flags and outputs of `show vocabulary` and `export vocabulary`, and the web app's vocabulary pages, are in [Commands](@/reference/commands.md#the-vocabulary).

## Sentences common to every Git host and engine

These sentences are in all four documents. A placeholder links its type under [Placeholder types](#placeholder-types).

{{ <vocabulary part="common" /> }}

## What a Git host or an engine adds

A sentence below is in both documents of that Git host or of that engine, and in no other; a sentence of GitLab with its own CI is in that document alone. A part that adds no sentence says so.

### GitLab

{{ <vocabulary part="gitlab" /> }}

### GitHub

{{ <vocabulary part="github" /> }}

### The repository's own CI

These sentences need the repository's own CI as the engine; [The language](#the-language) says what `validate` reports when the engine is another.

{{ <vocabulary part="ci" /> }}

### GitLab with its own CI

This sentence needs GitLab's own CI as the engine: GitHub cannot start a run on a pull request.

{{ <vocabulary part="gitlab-ci" /> }}

### Argo Workflows

{{ <vocabulary part="argo" /> }}

## Placeholder types {#placeholder-types}

Every built-in type, with its JSON Schema. A configuration's custom types are added to this list in its own vocabulary.

{{ <vocabulary part="types" /> }}

## Dynamic values {#dynamic-values}

Every field a dynamic value may read. How a template is written in a step is in [The language](#the-language).

{{ <vocabulary part="values" /> }}

## The language {#the-language}

{% raw %}
Every sentence, with what it does, an example, its placeholders and their types, is listed by [`sauron show vocabulary`](@/reference/commands.md#the-vocabulary) for the configured repository, engine and plugins.

### Engines and timing {#engines-and-timing}

- What names the engine and the repository: see [Units of test](@/concepts/units-of-test.md).
- There is no `within`. How long a workflow or a job may take is the scenario's to say (`should take at most`).
- `execution.scenario_timeout` bounds each scenario. A scenario that runs out of time still cleans up.
- A sentence that waits does so up to that timeout. `no workflow should be triggered` waits out the rest of it before it passes; `no job … should exist` checks once, after the workflow appears.

### Jobs {#jobs}

a job name covers every member of a matrix job, and `name[values]` names one member (`unit-test[linux, 18]`). A job `runs after` others when it started only once they had finished.

### Variables {#variables}

starting a workflow on the branch or the commit, and `a user triggers job`, each have a second sentence ending in `with the variables:` and a `| name | value |` table. GitHub dispatches them as inputs, GitLab as pipeline or job variables, Argo as the template's parameters or a suspended step's outputs. A push, a merge request and a start on the merge request take none.

`the project has the variables:` sets variables on the project itself, for the runs a push or a merge request starts, which carry none of their own. Each row becomes a plain variable of the project's CI: on GitLab a CI/CD variable of type variable, neither masked, hidden nor protected, for every environment (`*`); on GitHub a repository variable of Actions, read as `vars.<name>`. The values are filled as any cell is ([Dynamic values](#dynamic-values-in-a-step)).

- **They are never secrets.** A value shows in the project's settings, in the job logs and in Sauron's report and traces. Put a credential in a masked variable or a secret by hand, never with this sentence.
- **Every row is checked before the first is written.** A GitLab variable of that name that is masked, hidden, a file, or scoped to an environment other than `*` fails the step, and nothing is changed. A plain one is overwritten, and on GitLab made unprotected, so a run on the scenario's unprotected branch reads it. A name given twice fails the step.
- **The cleanup always puts them back:** a variable the scenario created is deleted, and one it overwrote gets its old value and, on GitLab, its protection back, whatever `execution.post_execution_cleanup.enabled` says.
- **They belong to the project, not to the scenario.** While the scenario runs, every run of the project reads them: another scenario's, run at the same time, and anyone's. Two scenarios that set one variable at the same time each read the last value written, and the first cleanup restores it for both. A process killed before its cleanup leaves them set.

### Quoting {#quoting}

the sentence decides whether a value is quoted. Its declaration writes `"{string}"` for a quoted value and `{string}` for a bare one, and a step writes the value the same way.
- Only the text types may be quoted: `{string}`, `{url}`, `{glob}`, `{regexp}` and `{[]string}`. Every other type is always bare: `{int}`, `{float}`, `{bool}`, `{status}`, `{duration}`, `{date}`, `{timestamp}`, `{size}`, an enum and the other lists. How a declaration, a plugin's too, writes its quotes is in [Quoting](@/reference/plugin-sdk.md#quoting).
- Every text placeholder of Sauron's own sentences is quoted (`job "{string}" log should match "{regexp}"`), so their steps read `job "build" log should match "ok\s+\d+"`.
- A quoted value may hold any text, a quote inside written `\"`; escapes apply only inside quotes. A bare value holds no whitespace, except inside a dynamic value, and no quote. A quoted list quotes each item (`"api", "web"`); a bare one does not (`api, web`).

### Typed values {#typed-values}

a value is checked before the method runs, and a value that is not valid fails the step naming its placeholder (`{status} "DONE": service: unknown status: "DONE"`, `{glob} "…": …`).
- `{glob}` (`using workflow`, `a new branch matching`) is a glob: `*` matches any run of characters, `/` included, and `?` one character; `[`, `]` and `\` are refused. `using workflow ""` selects every run.
- `{regexp}` must compile, `{url}` must be absolute, and `{status}` must be a known status.
- The tables (variables, artifacts, jobs, archive entries, headers, labels) must have their header; a jobs table's start modes and statuses must be known, and an entries table's `entry` must be a glob, its `size` a size and its `sha256` 64 hex digits.

### Dynamic values {#dynamic-values-in-a-step}

any value of a sentence, a table cell or a docstring may hold a Go template, filled when the step runs, before its value is converted.
- Every value may hold one, quoted or bare and whatever its type, whole or in the middle of the value: `the project "{{ .Parameters.project }}"`, `at most {{ .Parameters.limit }}`, `at most 2026.{{ .Values.n }}s`, `status should be {{ .Values.status }}`. A list's items are filled one by one when quoted, the whole list when bare.
- The template is filled before the value is converted. A bare value that held one must then still read as a value of its type, or the step fails, naming what it was filled as: `{duration} "2026.{{ .Values.n }}s": filled as "2026.xs": not a duration`, `{enum:AUTO,MANUAL} "{{ .Values.mode }}": filled as "LATER": not one of AUTO, MANUAL`.
- `validate` parses every template, so one that does not parse, or calls a function that is not allowed, is reported beforehand; what it fills is known only when the step runs.
- The namespaces:
  - `.Parameters` (the run's parameters);
  - `.Configuration`/`.Config`, the configuration's public view: the repository's `kind` and `url`, each engine's `kind`, `url`, `namespace`, `refParameter` and `$ref`, `execution` (without `poll` and `logs`) and `registries`. It never holds a token or plugin settings;
  - `.Repository` and `.Engine` (`Kind`, `URL`; the engine's `Name`, and `Namespace` for Argo);
  - `.Date` (`Day`, `Month`, `Year`, `Instant`): the execution's date, in UTC, as zero-padded text (`08`, `12`, `2026`), and `Instant`, the moment it was created as milliseconds since the Unix epoch (`1797084245123`), which tells apart two executions of the same day and the same second. It is taken once, when the execution is created: when the web app or an AI tool creates it, or when `sauron run` starts, before it reads the presets. Its presets are filled with it, and every scenario and step of the execution sees it, even when the execution waits in the queue past midnight;
  - `.HTTP.Servers.<name>.URL`, the URL of each `http.servers` entry; nothing else of a server, its `security` least of all, is reachable;
  - `.Git` (`Branch`, `Commit.SHA`/`ShortSHA`, `Event`, `At`), `.MergeRequest` (`ID`, `URL`) and `.Workflow` (`ID`, `URL`, `IID`), once a step has produced them. `.Workflow.IID` is the run's number: GitLab's pipeline `iid`, counted per project, and GitHub's `run_number`, counted per workflow file, so two workflows of one repository each have a run 1. Argo Workflows numbers no run, so `.Workflow.IID` fails there, naming the field;
  - `.Values`/`.Execution.Values`, the scenario's shared values;
  - `.Files`, the absolute path of each of the scenario's files, by name, once a step or a plugin sets one.
- No logic: only fields, each named outright (a parameter as `.Parameters.<name>`, never through parentheses), and the functions `trunc`, `lower`, `upper`, `replace`, `trimPrefix`, `trimSuffix`, `regexQuote` and `printf`. A missing value fails the step, naming it; there is no default. A literal `{{` is written `{{"{{"}}`.

### Custom placeholders {#custom-placeholders}

a plugin's sentence may name a type the configuration defines (`types`, see [Configuration](@/reference/configuration.md#configuration)), such as `the service is deployed to {environment}`; a project's own types (`spec.types` of [the index file](@/reference/configuration.md#index-file)) apply only to that project's parameters, never to a sentence. Sauron's own sentences use built-in placeholders only.
- A value is written as the built-in placeholder of its type: a `string` like `{string}`, quoted (`"{environment}"`) or bare as the sentence writes it; an `integer` like `{int}`, a `number` like `{float}`, a `boolean` like `{bool}`, always bare.
- A `string` type with an `enum` is always bare, one of its values (`deployed to staging`) or a dynamic value that fills to one. A word outside the enum leaves the step undefined, which [`validate`](@/reference/commands.md#sauron-validate) reports beforehand; a dynamic value filled to one fails the step (`filled as "qa": not an environment`). Integer, number and boolean enums are written like `{int}`/`{float}`/`{bool}` and fail the step with `not one of …`.
- The value is checked against the type once its dynamic values are filled, before the plugin is called; a value the type refuses fails the step naming the placeholder (`{replicas} "9": greater than 5`, `{environment} "Prod": does not match ^[a-z]+$`). `validate` reports a refused literal value beforehand.
- What the plugin receives, and what a plugin's sentence that names a type no configuration defines does: see [Custom placeholders](@/reference/plugin-sdk.md#custom-placeholders).

### Packages, images and runs {#packages-images-and-runs}

the built-in ecosystem sentences, with no plugin. Every text placeholder is quoted; the ecosystem is the bare word `maven` or `npm`; an argument list is written in brackets, `["--dry-run", "--verbose"]`. Authentication is what the host already has ([`registries`](@/reference/configuration.md#configuration)); Sauron stores no new secret.
- **Packages:** `the {enum:maven,npm} package "{string}" should exist`, `no {enum:maven,npm} package "{string}" should exist` and `the {enum:maven,npm} package "{string}" is downloaded as "{string}"`. The file it saves is an ordinary scenario file, so the `archive` and checksum sentences apply to it, and so do `file "{string}" should contain`, `should not contain`, `should match` and `should not match`.
  - **Coordinates:** Maven is `groupId:artifactId[:extension[:classifier]]:version` (extension `jar` by default); npm is `name@version`, split on the last `@`, the version being semver, so a dist-tag is refused. A coordinate that does not parse fails the step, naming the form. There is no version lookup (`RELEASE`, `LATEST`, ranges).
  - **SNAPSHOT:** a Maven `-SNAPSHOT` version resolves through the version's `maven-metadata.xml` to its newest build. The fetch key is the resolved URL, so a snapshot that moved is fetched anew; there is no `again` form, and the file keeps the registry's name.
  - **Integrity** is checked while downloading: Maven's sidecar (`.sha512`, else `.sha256`, else `.sha1`; none, nothing is checked) and npm's `dist.integrity` (the strongest of sha512, sha256 and sha1, else `dist.shasum`). A mismatch fails the step.
  - **Waiting:** `should exist` and `is downloaded as` poll while the registry says "not found" or fails transiently (`registries.<x>.pull_wait`); `no … should exist` checks once.
- **Images:** `the image "{string}" should exist`, `no image "{string}" should exist`, `the image "{string}" should have the labels {table}` (`label | value`), `the image "{string}" should be the image "{string}"` and `the image "{string}" digest is saved as "{string}"`. Only the manifest and the config are read from the registry, with no daemon and no layers. A reference needs a tag or a digest: an image with no tag is refused, never `latest`. Existence and the digest are those of the reference as published (the index of a multi-arch tag); the labels are those of `registries.container.platform`; `should be the image` compares the two digests. Only `should exist` waits.
- **Runs:** `file "{string}" is run` and `jar "{string}" is run`, each with an optional `with the arguments ["…"]`; `file` makes the scenario's own copy executable, `jar` runs `java -jar` (`$JAVA_HOME/bin/java` when `JAVA_HOME` is in `execution.commands.environment`, else `java` on `PATH`; a missing java fails, naming it).
  - A run happens in a new empty folder under the scenario's, with stdin closed and only the environment `execution.commands` allows.
  - It fails only when the process cannot start, an output exceeds `execution.commands.max_output` or the scenario's ctx ends (the process group gets SIGTERM, then SIGKILL after a short grace; anything it left running is killed). The exit code never fails a run: a process killed by a signal reports `-1`.
  - **The last result:** every run replaces one result (exit code, output, error output) that belongs to the scenario. `the exit code should be {int}`, and `the output` and `the error output` `should contain`, `should not contain`, `should match` and `should not match` read it; with no run yet, or after a run that failed, they fail saying nothing has run.
- **Containers:** `container "{string}" is run from the image "{string}"` (with an optional `with the arguments ["…"]`) is `run --rm --pull=always --quiet`, to completion, and its result is the last result. `container "{string}" is started from the image "{string}"` is `run -d --pull=always --quiet`, labelled `sauron.scenario=<id>` and named `sauron-<id>-<alias>`; `container "{string}" runs ["…"]` is `exec` in a started container, and an alias that was not started fails, naming it. A container gets none of the host's environment; the provider's CLI gets the engine variables the host sets (`DOCKER_HOST`, `DOCKER_CONTEXT`, `DOCKER_CONFIG`, `DOCKER_TLS_VERIFY`, `DOCKER_CERT_PATH`, `CONTAINER_HOST`, `CONTAINER_CONNECTION`, `XDG_RUNTIME_DIR`, `REGISTRY_AUTH_FILE`) beside the allowlist, and `--quiet` keeps the pull's progress out of the error output. Every started container is removed (`rm -f -v`) when the scenario ends, passed or failed.

### Git-only sentences {#git-only-sentences}

`the project has the variables:`, `the workflow is started on the merge request`, `a workflow should be triggered` and `no workflow should be triggered` need the repository's own CI as the engine (`$ref: repository`). With another engine they fail when they run. `sauron validate` reports each of them beforehand, as an `UNSUPPORTED-STEP` problem, when the engine is not the repository's own CI: the one `--engine` names, else the default (`default: true`), else the only engine configured, as in `run`; an unknown name is an error. `the workflow is started on the merge request` also needs that CI to be GitLab's: GitHub cannot start a run on a pull request, so with GitHub's own CI the sentence fails when it runs, `sauron validate` reports it beforehand and `sauron show vocabulary` does not list it. Push a commit to the pull request instead.

### What each built-in integration does not support {#unsupported}

- GitHub: no stage, no job artifacts, no start on a pull request, approvals without variables.
- GitLab: no workflow artifacts.
- Argo: no stage, no `CANCELED`, no artifact downloads; a start on the branch needs a named branch, as Argo has no default branch.
{% endraw %}
