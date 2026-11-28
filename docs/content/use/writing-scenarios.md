+++
title = "Writing scenarios"
description = "Which sentences a scenario may use, how a value is written, quoted and checked, what a dynamic value is, how a book runs its feature files, and how a group orders its scenarios."
weight = 2
aliases = ["use/language/", "use/books-and-groups/"]

[extra]
kind = "narrative"
audience = ["operator"]
level = "detail"
+++

A scenario is written in Gherkin, and every step is one sentence of a closed vocabulary: the sentences Sauron declares and those of the plugins you declare, with no step code of yours ({{ <ref id="ADR-0001" /> }}). A scenario never names its engine or its repository: the configuration owns where and how it runs ({{ <ref id="ADR-0003" /> }}). There is no `within`: a scenario asserts how long a workflow or a job may take with `should take at most`.

{% <devlab.callout type="tip" title="Takeaways"> %}
- Every step is a sentence that `sauron vocabulary` lists for your configuration; the sentence decides whether a value is quoted, and its placeholder's type decides which values it takes.
- A value may hold a dynamic value, filled when the step runs. Three sentences need the repository's own CI as the engine, and one of them GitLab's.
- A book is a directory of feature files, each with its own verdict. Scenarios in no group overlap up to the concurrency you configure; a scenario tagged `@sauron_group_<name>` runs one at a time with its group, in the order written.
{% </devlab.callout> %}

## What you need

A configuration that names your repository, your engine and your plugins ([Configuration reference](@/use/configuration.md)), as in [Getting started](@/use/getting-started.md). `sauron vocabulary` lists the sentences you may use with it, and needs no token ([Language reference](@/use/language-reference.md)). To run feature files together, a directory that holds them.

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

The [Language reference](@/use/language-reference.md) lists every sentence of Sauron for each Git host and engine, with its description, its example and its placeholders.

Which steps name a matrix job's member and which take variables is under **Jobs** and **Variables** in [The language](@/use/writing-scenarios.md#the-language). Variables are a table under the step:

```gherkin
When the workflow is started on the branch with the variables:
  | name        | value   |
  | ENVIRONMENT | staging |
  | DRY_RUN     | true    |
```

A step that no sentence matches errors its scenario as not implemented (reason `undefined`), and `sauron validate` does not report it.

## Placeholders and their types

The sentence writes `"{string}"` for a quoted value and `{string}` for a bare one, and your step writes the value the same way. The types take these values:

- `int`, `float` and `bool`: a number and `true` or `false`; `status`: `PENDING`, `RUNNING`, `WAITING`, `SUCCEEDED`, `FAILED`, `CANCELED` or `SKIPPED`;
- `duration` (`90s`), `size` (`512MiB`), `date` (`2026-11-22`) and `timestamp` (`2026-11-22T10:00:00Z`);
- `enum`: one of the words the sentence lists.

How a value is quoted, which values each type takes, and the custom types a plugin's sentence may name are under [The language](@/use/writing-scenarios.md#the-language).

## Dynamic values

Any value of a step, a table cell or a doc string may hold a Go template, filled when the step runs, such as a parameter of the run or the commit's short SHA:

{% raw %}
```gherkin
Then job "publish" log should contain "{{ .Parameters.version }}"
And job "publish" log should contain "{{ .Git.Commit.ShortSHA | upper }}"
```
{% endraw %}

What a template may read and call is under [The language](@/use/writing-scenarios.md#the-language), and every field it may read is in the [Language reference](@/use/language-reference.md#dynamic-values).

## Collections and groups {#collections-and-groups}

Run every feature file of a directory with one command, let scenarios overlap up to the concurrency you set, and put the ones that must not overlap in a group.

### Run a book

A book is the `.feature` files directly inside a directory. Its subdirectories and other files are ignored, and a directory with no feature file is an error. `run` and `validate` take the book as their path:

```sh
sauron validate --config sauron.yaml smoke
```

```text
ok       smoke/merge_request.feature (1 scenarios)
ok       smoke/release.feature (1 scenarios)
```

Each feature file is a unit of its own with its own verdict: it passes when every one of its scenarios passes, and the run passes when every feature file does. The report has a folder per scenario, `<report-dir>/<book>/<feature>/<scenario>/`, and the results keep the order written. {{ <ref id="FEAT-02" /> }} runs this book.

### Choose how many scenarios overlap

The scenarios in no group may overlap. `execution.concurrency` is the run's number of permits, N. It is 1 by default, and one per CPU when it is 0 or below:

```yaml
spec:
  execution:
    concurrency: 2
```

An engine may set a `concurrency` of its own, at least 1. When it is the selected engine, it lowers the run's number, so no more scenarios than that run at once. Here the Argo engine of the Configuration reference runs one scenario at a time:

```yaml
spec:
  engines:
    argo:
      kind: argo-workflows
      url: https://argo.example.com
      namespace: ci
      refParameter: revision
      concurrency: 1
```

While a scenario waits for its turn it shows `Waiting`. No order is guaranteed, and the scenarios of one feature file may overlap, so a scenario may not assume an order or rely on what another leaves behind. Each row of a Scenario Outline is a scenario of its own.

### Put scenarios in a group

A group is for the scenarios that must run one after another. Tag a scenario with `@sauron_group_<name>`:

{% raw %}
```gherkin
@sauron_group_release
Scenario: Release publishes the version from the commit
  Given the project "{{ .Parameters.project }}"
  And a new branch matching "release/*" based on "main"
  And the npm package version is staged as "{{ .Parameters.version }}"
  When a commit is pushed
  Then job "publish" log should contain "{{ .Parameters.version }}"
  And job "publish" log should contain "{{ .Git.Commit.ShortSHA | upper }}"
```
{% endraw %}

- The tag may be on the Feature, a Rule, the Scenario or Outline, or an Examples table.
- A group's scenarios run one after another in the order written, across the feature files of the run, taken in path order.
- A group holds one of the run's permits for its whole life. Groups get their permits first, in the order of their names, then the scenarios in no group, which run at most N minus the number of groups at once, and never fewer than one.
- A scenario in two different groups is an error, and so is a group name with a `,`, a `~` or a `&&`. `run` fails before any scenario runs, and `validate` reports it for its file.

The steps read {% raw %}`{{ .Parameters.project }}`{% endraw %} and {% raw %}`{{ .Parameters.version }}`{% endraw %}: values of the run, which you give with the repeatable `--parameter name=value` or with `SAURON_PARAMETER_<NAME>`, never in the configuration file. A missing value fails the step, naming it; there is no default. `validate` checks no dynamic value and takes no `--parameter`; `run` takes them:

```sh
sauron run --config sauron.yaml --parameter project=group/x --parameter version=1.4.0 smoke report
```

## What you get

Steps from your configuration's vocabulary, their values checked before they act. A verdict for each feature file, the progress of the whole run on the error output, and one report directory with a folder per scenario. When you press Ctrl-C once, the run drains: the scenarios still waiting are skipped, and the ones running finish and clean up.

The commands, their flags and the signals are in [Commands reference](@/use/commands.md). The keys execution.concurrency and an engine's concurrency are set in [Configuration reference](@/use/configuration.md). What each folder and file of a book's report holds is in [Report and telemetry](@/use/report-and-telemetry.md).

## Units of test {#units-of-test}

`run` and `validate` take one path: a **feature file** (`<feature>.feature`) or a **book** (`<book>/<feature>.feature`).

- **A feature file** must end in `.feature`; any other file is an error. Its scenarios' reports go to `<report-dir>/<feature>/<scenario>/`.
- **A book** is a directory of tests: the `.feature` files directly inside it. Its subdirectories and other files are ignored, and a book with no feature file is an error. Its scenarios' reports go to `<report-dir>/<book>/<feature>/<scenario>/`.
- **Each feature file is a unit of its own** with its own verdict: it passes when every one of its scenarios passes, and the run passes when every feature file does.
- **Scenarios in no group run in parallel**, at most max(N - G, 1) at once, N being `execution.concurrency` lowered to the selected engine's `concurrency` when set and G the number of groups in the run: they ask for that many of the N permits after the groups, and hold them from when they get them until the last of them ends, and a group's permit is not lent to them once the group ended. While they wait their scenarios show `Waiting`, and when the run is drained or cancelled before they have their permits, they are skipped without running. Each row of a Scenario Outline is a scenario of its own. No order is guaranteed, and scenarios of one feature file may overlap, so they may not assume an order or share what one leaves behind.
- **A group runs one scenario at a time.** A scenario tagged `@sauron_group_<name>`, on its Feature, a Rule, the Scenario or Outline, or an Examples table, belongs to the group `<name>`. A group's scenarios run one after another in the order written, across the feature files of the run (the files in path order), and the group holds one of the N permits for its whole life. The permits are asked for first come, first served, the groups first, in the order of their names, then the scenarios in no group: while a group waits its scenarios show `Waiting`, and when the run is drained or cancelled before the group has its permit, its scenarios are skipped without running. A scenario in two different groups is an error, and so is a group name with a `,`, a `~` or a `&&` (the tag filter would read it as an expression): `run` fails before any scenario runs, and `validate` reports it for its file.
- **Results and the report keep the order written**, groups or not.

## The language {#the-language}

{% raw %}
Every sentence, with what it does, an example, its placeholders and their types, is listed by [`sauron vocabulary`](@/use/commands.md#the-vocabulary) for the configured repository, engine and plugins.

**Engines and timing**
- A scenario never names its engine or repository: the configuration does.
- There is no `within`. How long a workflow or a job may take is the scenario's to say (`should take at most`).
- `execution.scenario_timeout` bounds each scenario. A scenario that runs out of time still cleans up.
- A sentence that waits does so up to that timeout. `no workflow should be triggered` waits out the rest of it before it passes; `no job … should exist` checks once, after the workflow appears.

**Jobs:** a job name covers every member of a matrix job, and `name[values]` names one member (`unit-test[linux, 18]`). A job `runs after` others when it started only once they had finished.

**Variables:** starting a workflow on the branch or the commit, and `a user triggers job`, each have a second sentence ending in `with the variables:` and a `| name | value |` table. GitHub dispatches them as inputs, GitLab as pipeline or job variables, Argo as the template's parameters or a suspended step's outputs. A push, a merge request and a start on the merge request take none.

**Quoting:** the sentence decides whether a value is quoted. Its declaration writes `"{string}"` for a quoted value and `{string}` for a bare one, and a step writes the value the same way.
- Only the text types may be quoted: `{string}`, `{url}`, `{glob}`, `{regexp}` and `{[]string}`. Every other type is always bare: `{int}`, `{float}`, `{bool}`, `{status}`, `{duration}`, `{date}`, `{timestamp}`, `{size}`, an enum and the other lists. A declaration that quotes one is an error, a plugin's too.
- Every text placeholder of Sauron's own sentences is quoted (`job "{string}" log should match "{regexp}"`), so their steps read `job "build" log should match "ok\s+\d+"`.
- A quoted value may hold any text, a quote inside written `\"`; escapes apply only inside quotes. A bare value holds no whitespace, except inside a dynamic value, and no quote. A quoted list quotes each item (`"api", "web"`); a bare one does not (`api, web`).

**Typed values:** a value is checked before the method runs, and a value that is not valid fails the step naming its placeholder (`{status} "DONE": service: unknown status: "DONE"`, `{glob} "…": …`).
- `{glob}` (`using workflow`, `a new branch matching`) is a glob: `*` matches any run of characters, `/` included, and `?` one character; `[`, `]` and `\` are refused. `using workflow ""` selects every run.
- `{regexp}` must compile, `{url}` must be absolute, and `{status}` must be a known status.
- The tables (variables, artifacts, jobs, archive entries, headers, labels) must have their header; a jobs table's start modes and statuses must be known, and an entries table's `entry` must be a glob, its `size` a size and its `sha256` 64 hex digits.

**Dynamic values:** any value of a sentence, a table cell or a docstring may hold a Go template, filled when the step runs, before its value is converted.
- Every value may hold one, quoted or bare and whatever its type, whole or in the middle of the value: `the project "{{ .Parameters.project }}"`, `at most {{ .Parameters.limit }}`, `at most 2026.{{ .Values.n }}s`, `status should be {{ .Values.status }}`. A list's items are filled one by one when quoted, the whole list when bare.
- The template is filled before the value is converted. A bare value that held one must then still read as a value of its type, or the step fails, naming what it was filled as: `{duration} "2026.{{ .Values.n }}s": filled as "2026.xs": not a duration`, `{enum:AUTO,MANUAL} "{{ .Values.mode }}": filled as "LATER": not one of AUTO, MANUAL`.
- `validate` parses every template, so one that does not parse, or calls a function that is not allowed, is reported beforehand; what it fills is known only when the step runs.
- The namespaces:
  - `.Parameters` (the run's parameters);
  - `.Configuration`/`.Config`, the configuration's public view: the repository's `kind` and `url`, each engine's `kind`, `url`, `namespace`, `refParameter` and `$ref`, `execution` (without `poll` and `logs`) and `registries`. It never holds a token or plugin settings;
  - `.Repository` and `.Engine` (`Kind`, `URL`; the engine's `Name`, and `Namespace` for Argo);
  - `.Git` (`Branch`, `Commit.SHA`/`ShortSHA`, `Event`, `At`), `.MergeRequest` (`ID`, `URL`) and `.Workflow` (`ID`, `URL`), once a step has produced them;
  - `.Values`/`.Execution.Values`, the scenario's shared values;
  - `.Files`, the absolute path of each of the scenario's files, by name, once a step or a plugin sets one.
- No logic: only fields and the functions `trunc`, `lower`, `upper`, `replace`, `trimPrefix`, `trimSuffix`, `regexQuote` and `printf`. A missing value fails the step, naming it; there is no default. A literal `{{` is written `{{"{{"}}`.

<a id="custom-placeholders"></a>**Custom placeholders:** a plugin's sentence may name a type the configuration defines (`spec.types`, see [Configuration](@/use/configuration.md#configuration)), such as `the service is deployed to {environment}`; Sauron's own sentences use built-in placeholders only.
- A value is written as the built-in placeholder of its type: a `string` like `{string}`, quoted (`"{environment}"`) or bare as the sentence writes it; an `integer` like `{int}`, a `number` like `{float}`, a `boolean` like `{bool}`, always bare.
- A `string` type with an `enum` is always bare, one of its values (`deployed to staging`) or a dynamic value that fills to one. A word outside the enum leaves the step undefined, which `validate` does not report; a dynamic value filled to one fails the step (`filled as "qa": not an environment`). Integer, number and boolean enums are written like `{int}`/`{float}`/`{bool}` and fail the step with `not one of …`.
- The value is checked against the type once its dynamic values are filled, before the plugin is called; a value the type refuses fails the step naming the placeholder (`{replicas} "9": greater than 5`, `{environment} "Prod": does not match ^[a-z]+$`). `validate` reports a refused literal value beforehand.
- The plugin receives the base value: a string, an int64, a float64 or a bool.
- A plugin's sentence that names a type the configuration does not define fails every command that launches the plugins.

**Packages, images and runs:** the built-in ecosystem sentences, with no plugin. Every text placeholder is quoted; the ecosystem is the bare word `maven` or `npm`; an argument list is written in brackets, `["--dry-run", "--verbose"]`. Authentication is what the host already has ([`registries`](@/use/configuration.md#configuration)); Sauron stores no new secret.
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

**Git-only sentences:** `the workflow is started on the merge request`, `a workflow should be triggered` and `no workflow should be triggered` need the repository's own CI as the engine (`$ref: repository`). With another engine they fail when they run. `sauron validate` reports each of them beforehand (`validate: line N: scenario "…": "…": integration: …`) when the engine is not the repository's own CI: the default engine (`default: true`), or the one `--engine` names, as in `run`; an unknown name is an error. `the workflow is started on the merge request` also needs that CI to be GitLab's: GitHub cannot start a run on a pull request, so with GitHub's own CI the sentence fails when it runs, `sauron validate` reports it beforehand and `sauron vocabulary` does not list it. Push a commit to the pull request instead. With no default and no `--engine`, the repository's own CI runs, and only that sentence on GitHub is reported.

**What each provider does not support**:
- GitHub: no stage, no job artifacts, no start on a pull request, approvals without variables.
- GitLab: no workflow artifacts.
- Argo: no stage, no `CANCELED`, no artifact downloads; a start on the branch needs a named branch, as Argo has no default branch.
{% endraw %}
