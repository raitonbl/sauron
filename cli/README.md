# Hecate CLI

The `hecate` binary (`github.com/delfimarime/hecate/cli`). What Hecate is, the other modules and the glossary are in the root [README](../README.md); the rules this module follows are in [CONSTITUTION.md](CONSTITUTION.md), on top of the root [CONSTITUTION](../CONSTITUTION.md).

## Layout

- `cmd/main.go` is the entry point; everything else is under `internal/`: `app`, `cmd` (with the page's `web`), `engine`, `usecase` and `integration` (with `runtime`, `service`, `plugin` and `builtin`). See [Architecture](#architecture).
- `api/vocabulary/<version>/vocabulary.schema.json` is the JSON Schema of the [vocabulary document](#the-vocabulary-document), one directory per `apiVersion` (`v1alpha1`).
- It builds against the sibling `plugin-sdk/` (see the dependency rules in the root [Constitution](../CONSTITUTION.md)), so `go install …/cli/cmd@version` does not work; `make cli/build` is the build.

## Commands

Run them from the repo root (the root `Makefile` delegates to `cli/Makefile`):

```sh
make cli/build              # bin/hecate with ldflags (package.json version + VERSION_SUFFIX, git hash)
make cli/test               # go test -race ./...
make cli/cover              # coverage profile + total (mock packages are left out)
make cli/lint               # golangci-lint 2.14.0
make cli/dist               # bin/<GOOS>_<GOARCH>/hecate for one platform (GOOS, GOARCH default to the host's); static, no cgo
make cli/sbom               # CycloneDX SBOM of that platform's binary in cli/sbom/ (trivy 0.76.2)
```

To run a single test: `cd cli && go test -race -run 'TestUseCaseExecute$' ./internal/usecase/run/`.

## Using Hecate

### Commands and flags

- `hecate run <path>...` runs the scenarios and prints each unit's verdict and each scenario's outcome (`passed`, `failed`, `errored`, `skipped`). It exits non-zero when a unit did not pass.
- `hecate validate <path>...` checks the feature files before anything runs. It calls no Git host or engine, but it starts every declared plugin (calling its `Configure`) to read its sentences, so the plugin binaries must be there. It reports:
  - a file that does not parse;
  - each Git-only step, when the engine (the default one, or `--engine`) is not the repository's own CI;
  - each literal value of a [custom placeholder](#custom-placeholders) that its type refuses, with the message the step would fail with when it runs (`validate: line 2: scenario "y": "deploy to \"Prod\"": {environment} "Prod": does not match ^[a-z]+$`). A value holding a dynamic value (`{{ }}`) is not checked, nor are the built-in values of a plugin's sentence.

  It exits non-zero when a file is invalid. A plugin that does not start, or whose sentence names a type the configuration does not define, fails it (`plugin "<p>": sentence "<s>": runtime: "<s>": {<name>} is not a type the configuration defines`).
- `hecate vocabulary [file]` (alias `vocab`) shows what scenarios can be written with the configured repository, engine and plugins: see [The vocabulary](#the-vocabulary).
- `hecate version` prints the name, version and commit. A build without ldflags is `dev` (`none`).

| Flag | `run` | `validate` | `vocabulary` |
|---|---|---|---|
| `--config <file>`, `--set key=value` (repeatable), `--engine <name>` | yes | yes | yes |
| `--repository-kind` | yes | no: rejected as unknown | yes |
| `--repository-{url,token}`, `--parameter name=value` (repeatable) | yes | no: rejected as unknown | no: rejected as unknown |
| `--output-dir <dir>` | yes | no | no |
| `--format html\|json\|yaml`, `--addr <host:port>` | no | no | yes |

**Signals:** the first SIGINT or SIGTERM cancels the run. Scenarios that have not started are skipped (outcome `skipped`); those running still clean up. A second signal kills the process.

### Units of test

A path given to a command is either a **book** or a **feature file**.

- **A book** is a directory.
  - Its feature files at the root, and those directly inside each immediate subdirectory, form one unit; deeper directories are ignored.
  - A book passes or fails as a whole.
  - Its logs go to `<dir>/<book>/[<subdir>/]<feature>/<scenario>.log`.
- **A feature file** given directly is a unit on its own, logged to `<dir>/<feature>/<scenario>.log`.

### Configuration

**The file** opens with a header, and every setting goes under `spec`:

```yaml
apiVersion: hecate.delfimarime.github.io/v1alpha1
kind: Configuration
spec:
  repository:
    kind: gitlab
    url: https://gitlab.example.com
    token: glpat-…            # prefer HECATE_REPOSITORY_TOKEN
  engines:
    gitlab-ci:
      $ref: repository
      default: true
    argo:
      kind: argo-workflows
      url: https://argo.example.com
      namespace: ci
      refParameter: revision
  execution:
    concurrency: 2
    scenario_timeout: 45m
    post_execution_cleanup:
      enabled: true
  log:
    level: info
  home: ~/.hecate
  types:
    environment:
      type: string
      enum: [dev, staging, prod]
      description: Where a service is deployed.
  plugins:
    deployer:
      file: deployer.plugin
      settings:
        url: https://deploy.example.com
```

- A missing or other `apiVersion` or `kind` is an error naming the expected value (`config: invalid: <file>: apiVersion "<got>" is not hecate.delfimarime.github.io/v1alpha1`, `… kind "<got>" is not Configuration`).
- A top-level key other than `apiVersion`, `kind` and `spec` is an error (`… <key> is not apiVersion, kind or spec: every setting goes under spec`); `spec` must be a mapping. A header with no `spec` gives the defaults.
- The header and the `spec` level exist only in the file. Every key path in this README (`execution.scenario_timeout`, `types.<name>`) is relative to `spec`, and is the path the environment and `--set` use.

**Sources**
- `--config` names a file, and `--set key=value` overrides single keys, with no `spec.` prefix (`--set execution.scenario_timeout=45m`); the `run`-only flags win over `--set`.
- Environment variables use the `HECATE_` prefix: the binary's name in upper case (`HECATE_EXECUTION_SCENARIO_TIMEOUT`). They override only keys the file or the defaults already have, so they cannot declare a custom type or a plugin by themselves; `--set` can.
- `run`, `validate` and `vocabulary` always decode the configuration, so a bad `--config` fails them.
- An unknown key is rejected.

**Types of values:** a value in the file must have the YAML/JSON type its key declares; nothing is converted.
- Refused: a scalar for a list (`enum: dev`), text for a number or a boolean (`concurrency: "2"`, `enabled: "false"`), a number or a boolean for text (`url: 7`, `pattern: true`), a fraction for an integer (`concurrency: 2.5`), a mapping for a list, a list for a mapping (`types: [a]`), a duration written as a number (`scenario_timeout: 20`), and a key with no value (`token:`), except inside a plugin's `settings`.
- The error is the decoder's, naming the key path and the expected type: `config: invalid: <file>: decode: … 'types[x].pattern' expected type 'string', got unconvertible type 'int'`, `'execution.concurrency' 2.5 is not an integer`. A key with no value is named by its path in lower case: `types.x.minlength has no value`.
- Environment variables and `--set` are text by nature and are parsed to the key's type (a number, a boolean, a duration, a list split on commas). Text that does not parse is an error naming the key and the type: `'execution.concurrency' cannot parse value as 'int'`.

**`repository`:** exactly one, with `kind` (`gitlab` or `github`), `url` and `token`.
- Overridden by `--repository-{kind,url,token}` and `HECATE_REPOSITORY_*`.
- GitLab with no `url` is gitlab.com.
- GitHub with no `url`, `github.com` or `api.github.com` is the public service; any other url is GitHub Enterprise.

**`engines`:** named. Each engine is either:
- `$ref: repository`, the repository's own CI; or
- `kind: argo-workflows`, with a required `url`, `namespace` and `refParameter` (the template parameter that receives the branch or commit SHA), and an optional `token`.

**Which engine runs:** the scenarios of a command run on one engine.
- Any engine may say `default: true` (false when absent); at most one may.
- The engine is the one `--engine <name>` names (it must be configured), else the default. A single engine is not the default unless marked.
- With neither, the repository's own CI runs.

**`execution`**
- `concurrency`: scenarios run at once (default 1).
- `scenario_timeout`: how long a scenario may take (default 30m).
- `post_execution_cleanup.enabled` (default true): whether the merge requests a scenario opened are closed once it has run; one it names with `the merge request {int} is open` is never closed. The rest of the cleanup always happens, passed or failed, timed out or interrupted: the new branches are deleted, and unfinished pipelines, workflow runs and Argo workflows are cancelled or stopped. A commit on an existing branch is never undone.

**Parameters:** a run's own values, which scenarios read as `{{ .Parameters.<name> }}`.
- Given with the repeatable `--parameter name=value`, or `HECATE_PARAMETER_<NAME>` (the name arrives in lower case); the flag wins.
- A name is letters, digits and underscores. They are never in the configuration file: a `parameters` key under `spec` is rejected.

**`log.level`:** default `info`; env `HECATE_LOG_LEVEL`.

**`home`:** Hecate's own directory; default `~/.hecate`; env `HECATE_HOME` (the binary's name, upper case, then `_HOME`). A leading `~` is expanded.

**`plugins`:** every plugin must be declared, by name:

```yaml
apiVersion: hecate.delfimarime.github.io/v1alpha1
kind: Configuration
spec:
  plugins:
    registry:
      file: registry.plugin   # absolute, or relative to <home>/plugin/
      settings:               # optional; passed to the plugin's Factory
        url: https://nexus.local
```

- `file` is required. It must exist and be executable, or every command that reads the configuration fails, naming the plugin.
- viper lowercases map keys, so plugin names and setting keys reach the plugin in lower case (`authToken` arrives as `authtoken`).
- `--set plugins.<name>.settings.<key>=<value>` works; the environment cannot declare plugins or settings.
- `validate` and `vocabulary` start every declared plugin; `run` does not yet, as the engine binds no sentences.

**`types`:** the custom placeholder types, by name, which plugins' sentences use as `{<name>}` ([Custom placeholders](#custom-placeholders)). Each is a subset of JSON Schema for one simple type:

```yaml
apiVersion: hecate.delfimarime.github.io/v1alpha1
kind: Configuration
spec:
  types:
    environment:
      type: string
      enum: [dev, staging, prod]
    replicas:
      type: integer
      minimum: 1
      maximum: 5
      examples: [3]
```

- **Names:** a lowercase identifier (`[a-z][a-z0-9_]*`) that is no built-in placeholder or block (`string`, `table`, …). Like every key, a name is lowercased when it is read, so `Environment` defines `environment`; a name that is not an identifier once lowercased (`my-env`), or that then shadows a built-in (`String`), is an error. A type declared with no definition (`name:` or `name: {}`) is an error: `type "<name>" has no definition`.
- **`type`** (required) is `string`, `integer`, `number` or `boolean`; `object`, `array` and anything else are errors.
- **Keywords:**
  - `format`, `enum`, `description` and `examples` apply to any type;
  - `pattern`, `minLength` and `maxLength` to a string only;
  - `minimum`, `maximum`, `exclusiveMinimum` and `exclusiveMaximum` to an integer or a number only.

  Another keyword, or one that does not apply to the type, is an error. Keywords are read case-insensitively, so an unknown one is reported in lower case (`unknown keywords multipleof`).
- **Their values,** in the file: text for `type`, `pattern`, `format` and `description`; a list for `enum` and `examples`; a number for the bounds; an integer for the lengths ([Types of values](#configuration)).
- **What is checked:**
  - `pattern` is Go RE2, unanchored, and must compile; lengths count characters; `format` is an annotation and is never checked;
  - lengths must not be negative, and bounds must be finite; bounds or lengths that leave no value (no integer, for `integer`) are an error (`exclusiveMinimum 3 and exclusiveMaximum 3 leave no value`);
  - `enum` must not be empty; each value must be of the type, not an empty string, and meet the type's other keywords; each of `examples` must be a value the type takes.
- **Numbers** are compared exactly, but the bounds are 64-bit floats, so a bound beyond 2^53 is rounded.
- `--set types.<name>.<keyword>=<value>` works (`--set types.environment.enum=dev,prod`). Text given to `--set types.x.enum` stays text, so an integer type refuses it as not an integer.

### The language

Every sentence, with what it does, an example, its placeholders and their types, is listed by [`hecate vocabulary`](#the-vocabulary) for the configured repository, engine and plugins.

**Engines and timing**
- A scenario never names its engine or repository: the configuration does.
- There is no `within`. How long a workflow or a job may take is the scenario's to say (`should take at most`).
- `execution.scenario_timeout` bounds each scenario. A scenario that runs out of time still cleans up.
- A sentence that waits does so up to that timeout. `no workflow should be triggered` waits out the rest of it before it passes; `no job … should exist` checks once, after the workflow appears.

**Jobs:** a job name covers every member of a matrix job, and `name[values]` names one member (`unit-test[linux, 18]`). A job `runs after` others when it started only once they had finished.

**Variables:** starting a workflow on the branch or the commit, and `a user triggers job`, each have a second sentence ending in `with the variables:` and a `| name | value |` table. GitHub dispatches them as inputs, GitLab as pipeline or job variables, Argo as the template's parameters or a suspended step's outputs. A push, a merge request and a start on the merge request take none.

**Typed values:** a value is checked before the method runs, and a value that is not valid fails the step naming its placeholder (`{status}: step: "DONE" is not a service.Status: service: unknown status`, `{glob} "…": …`).
- `{glob}` (`using workflow`, `a new branch matching`) is a quoted glob: `*` matches any run of characters, `/` included, and `?` one character; `[`, `]` and `\` are refused. `using workflow ""` selects every run.
- `{regexp}` must compile, `{url}` must be absolute, and `{status}` must be a known status.
- The tables (variables, artifacts, jobs) must have their header; a jobs table's start modes and statuses must be known.

**Dynamic values:** any value of a sentence, a table cell or a docstring may hold a Go template, filled when the step runs, before its value is converted.
- In a quoted value (`the project "{{ .Parameters.project }}"`), in each quoted item of a list, or bare where the placeholder is unquoted (`at most {{ .Parameters.limit }}`), except `{status}`, `{bool}`, `{[]bool}` and an enum.
- The namespaces:
  - `.Parameters` (the run's parameters);
  - `.Configuration`/`.Config`, the configuration's public view (`config.Configuration.Public()`): the repository's `kind` and `url`, each engine's `kind`, `url`, `namespace`, `refParameter` and `$ref`, and `execution`. It never holds a token or plugin settings;
  - `.Repository` and `.Engine` (`Kind`, `URL`; the engine's `Name`, and `Namespace` for Argo);
  - `.Git` (`Branch`, `Commit.SHA`/`ShortSHA`, `Event`, `At`), `.MergeRequest` (`ID`, `URL`) and `.Workflow` (`ID`, `URL`), once a step has produced them;
  - `.Values`/`.Execution.Values`, the scenario's shared values.
- No logic: only fields and the functions `trunc`, `lower`, `upper`, `replace`, `trimPrefix`, `trimSuffix`, `regexQuote` and `printf`. A missing value fails the step, naming it; there is no default. A literal `{{` is written `{{"{{"}}`.

<a id="custom-placeholders"></a>**Custom placeholders:** a plugin's sentence may name a type the configuration defines (`spec.types`, see [Configuration](#configuration)), such as `the service is deployed to {environment}`; Hecate's own sentences use built-in placeholders only.
- A value is written as the built-in placeholder of its type: a `string` quoted like `{string}`, with dynamic values; an `integer` like `{int}`, a `number` like `{float}`, a `boolean` like `{bool}`.
- A `string` type with an `enum` is written bare, as one of its values (`deployed to staging`), and takes no dynamic value. A word outside the enum leaves the step undefined, which `validate` does not report. Integer, number and boolean enums are written like `{int}`/`{float}`/`{bool}` and fail the step with `not one of …`.
- The value is checked against the type once its dynamic values are filled, before the plugin is called; a value the type refuses fails the step naming the placeholder (`{replicas} "9": greater than 5`, `{environment} "Prod": does not match ^[a-z]+$`). `validate` reports a refused literal value beforehand.
- The plugin receives the base value: a string, an int64, a float64 or a bool.
- A plugin's sentence that names a type the configuration does not define fails every command that starts the plugins.

**Git-only sentences:** `the workflow is started on the merge request`, `a workflow should be triggered` and `no workflow should be triggered` need the repository's own CI as the engine (`$ref: repository`). With another engine they fail with `integration.ErrNotGitEngine` when they run. `hecate validate` reports each of them beforehand (`validate: line N: scenario "…": "…": integration: …`) when the engine is not the repository's own CI: the default engine (`default: true`), or the one `--engine` names, as in `run`; an unknown name is an error. With no default and no `--engine`, the repository's own CI runs and there is nothing to report.

**What each provider does not support** (the specification's Service support tab):
- GitHub: no stage, no job artifacts, no start on a pull request, approvals without variables.
- GitLab: no workflow artifacts.
- Argo: no stage, no `CANCELED`; a start on the branch needs a named branch, as Argo has no default branch.

### The vocabulary

`hecate vocabulary [file]` (alias `vocab`) shows what scenarios can be written with the configuration: the sentences, every placeholder type and the dynamic values.

- **What it holds:**
  - the sentences usable with the configured repository and engine: the Git-only sentences are left out when the engine is not the repository's own CI, and every enabled plugin's sentences are added;
  - every built-in placeholder type, used or not, and the configuration's custom types;
  - every field a dynamic value may read.
- **The engine:** it needs one, from `--engine` or the configuration's `default: true`; with none it fails with `vocabulary: the vocabulary depends on the engine; set --engine`. `--repository-kind` overrides the repository's kind.
- **Credentials:** it calls no Git host or engine, and has no `--repository-url` or `--repository-token`. A repository in the configuration must still have its token, since every command checks the configuration's shape.
- **Plugins:** it starts them and reads their sentences, as `validate` does.
- **Outputs**, by `--format` (default `html`):
  - `json` or `yaml`: the [document](#the-vocabulary-document) on the standard output, or written to `file`. JSON is indented by two spaces; YAML too.
  - `html` with `file`: one self-contained page written there.
  - `html` without `file`: the page served on `--addr` (default `127.0.0.1:0`, loopback on a free port). It prints `http://<addr>/`, answers only `GET /` (anything else is a 404), and stops on Ctrl-C, letting requests in flight finish for up to 5s. `--addr` is ignored otherwise.
  - An unknown format is an error before anything starts.

**The page** is one HTML file with its CSS, its script and the document inside; it loads nothing from anywhere else (no CDN, no web fonts) and follows the system's light or dark theme. Without JavaScript it shows a notice.
- The header shows the CLI's version (its commit on hover), the repository and the engine, and offers the document as `vocabulary.json` and `vocabulary.yaml`, generated in the page.
- Two tabs: **Sentences**, and **Types and values** (every type, custom ones tagged "from the configuration", with its schema; every dynamic value as `{{ .Path }}`).
- A search box over both tabs: every word must match a sentence's text, its description or its placeholders (names, types, table columns).
- On the Sentences tab only: a **Source** menu (All, then core and each plugin, with counts, searchable) and **Sort**: keyword then text (the default), text, or source then keyword then text. Keywords are always in the order Given, When, Then. A sentence's source is never shown on it.
- A row opens to show its full description, a Copy button (copying "Keyword text"), its placeholders with their types' descriptions and schemas, its table's columns (name, required, type) and its example. Several rows may be open at once.

#### The vocabulary document

```yaml
apiVersion: hecate.delfimarime.github.io/v1alpha1
kind: Vocabulary
metadata:
  cli: {version: 1.0.0, hash: 0123abc}
  repository: gitlab      # the repository's kind
  engine: gitlab-ci       # the engine's name in the configuration
spec:
  types:
    - {name: duration, description: …, schema: {type: string, format: duration}, builtin: true}
    - {name: environment, description: …, schema: {type: string, enum: [dev, staging, prod]}, builtin: false}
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

- Its JSON Schema is `api/vocabulary/v1alpha1/vocabulary.schema.json` (draft 2020-12, no extra keys anywhere); the tests validate the command's output against it. A new format gets a new `apiVersion` and directory.
- Every key is always written, except a sentence's `block` and a plugin table's `columns`.
- **Order:** types by name; dynamic values by path; sentences by keyword (Given, When, Then), then text, then source.
- **`types`:** the built-ins are `string`, `int`, `float`, `bool`, their lists `[]string`, `[]int`, `[]float`, `[]bool`, `url`, `status`, `glob`, `regexp`, `duration`, `date`, `timestamp`, `size`, `enum`, and the blocks `table` and `docstring`. Each has a description and a JSON Schema (`duration` is `{type: string, format: duration}`, `status` an `enum` of the statuses). A custom type's schema is the keywords the configuration sets.
- **`dynamicValues`** are generated from the template data a scenario has, not written by hand; `<name>` and `<key>` stand for any key of a map (`.Parameters.<name>`, `.Values.<key>`).
- **`sentences`:**
  - `keyword` is the usual Gherkin keyword (godog accepts any); plugins' sentences are always `Then`.
  - `example` is a step as written in a scenario, without its keyword; a block follows on the next lines, indented by two spaces.
  - `source` is `core` or the plugin's name, kept for filtering and sorting.
  - A parameter's `name` and `type` are both the placeholder as written between its braces: a type in `types`, or `enum:<choices>` for the `enum` type. A column's `type` follows the same rule.
  - `block.kind` is `table` or `docstring`. Hecate's tables list their columns; a plugin's table lists none.

### Telemetry

**Logs**
- ECS JSON on stderr; stdout is the command's output.
- Tagged with `service.name` and `service.version`.
- At debug, every HTTP request logs a line: `http.request.method`, `url.full` (without credentials or query), `http.response.status_code`, `event.duration`, and the trace.

**Traces** are OpenTelemetry, off unless `OTEL_TRACES_EXPORTER` names an exporter:
- `otlp`: over `OTEL_EXPORTER_OTLP_[TRACES_]PROTOCOL`, `grpc` or `http/protobuf` (the default). The exporters read the other `OTEL_EXPORTER_OTLP_*` themselves.
- `console`: JSON on stderr.

**Spans:** each command is one root span named by its path (`hecate run`). Nested under it:
- `discover`;
- `parse`, per file;
- every HTTP request;
- every gRPC call to a plugin.

Plugins receive none of Hecate's environment, `OTEL_*` included. They continue the trace from each call's `traceparent` and send their spans back to Hecate, which exports them with its own (see [Plugins](#plugins-internalintegrationplugin)).

## Architecture

All paths below are under `cli/`.

### Entry point and wiring

- **`cmd/main.go`** holds `AppName`, `AppVersion` and `AppHash` (defaults `hecate`, `dev`, `none`), set with `-ldflags`. `AppName` also sets the environment prefix.
  - It runs the root command with `ExecuteContext` on a `signal.NotifyContext` of SIGINT and SIGTERM. Once the first signal cancels it, the default handling is restored, so a second signal kills.
- **`internal/app`** is the application's core: what every invocation shares, whatever runs on it.
  - **The base graph** (`app.newFxOptions`): the `config.BuildInfo`, `afero.Fs` (`afero.NewOsFs`), the configuration, telemetry and the `*http.Client`. The client starts plain, with no timeout of its own (the request's ctx bounds it), and every member of the graph's `http.client` group, a `func(*http.Client)`, configures it.
  - **The lifecycle:** `app.Execute[T]` takes the build, a function and extra `fx.Option`s. It creates the fx application of the base graph and those options, starts it, calls the function with the use case `T`, and stops it, even on failure, on a ctx cut from the command's cancellation. A constructor that fails is reported by its own error (`dig.RootCause`).
  - **The root span:** the root command's `PersistentPreRun` records the command path (`app.WithCommand`), and `Execute` opens the root span with it, on the graph's `trace.TracerProvider` (a no-op when the graph has none), and ends it with `telemetry.End(span, err)`.
- **`internal/app/config`** loads `Configuration`.
  - Its sources are `config.Option`s: `WithFile`, `WithOverrides`, `WithEngine`, `WithParameters`. `config.WithSources(opts...)` supplies them to the graph as an `fx.Option`; without it, only the defaults and the environment are read.
  - `load.go`: the file is read by a viper of its own (`readSpec`), which checks the header (`APIVersion`, `ConfigurationKind`) and the top-level keys, then `checkSpec` (`strict.go`) decodes its `spec` into a throwaway `Configuration` with no weak typing (hooks `durationText` and `wholeNumbers`) and refuses keys with no value (`checkValues`, plugin settings aside) and types with no definition. `mergeFile` merges that `spec` into the main viper, under the same keys as the defaults, the environment and `--set`. The final `Unmarshal` stays weak, so it is the path that parses environment and `--set` text.
  - `Configuration.validate` checks the shape on load, `validateTypes` included.
  - `types.go`: `Type` is a custom type (`Configuration.Types`, `spec.types`), the JSON Schema subset with its unknown keywords kept in a `,remain` field; `validate` checks it (names through `expression.CheckCustomName`), and `Type.Checker()` returns the check of one value (type, enum, length, pattern, bounds), the pattern compiled once. Numbers are compared as exact `*big.Float`s.
  - `Configuration.Engine()` returns the selected engine (`EngineName`).
  - `Configuration.Public()` is the credential-free view, tested to hold no token; it is the only view of the configuration templates see.
- **What a command adds:** the configuration's sources, the engine (`engine.NewFxOptions`) and its use case, passed as extra options to `app.Execute`. fx builds everything else, and only what the use case needs.
- **`internal/app/telemetry`**:
  - provides the `*zap.Logger` (ECS encoder, `go.elastic.co/ecszap`), which is also fx's event logger, logging fx events at debug;
  - provides the OpenTelemetry `trace.TracerProvider`. It is built with the graph; its batch processor and exporter are created when the application starts, with the start's ctx, and flushed when it stops. With traces off it is a no-op. It is injected, never installed as OpenTelemetry's global;
  - provides the `telemetry.Relay` of the plugins' spans, which feeds the same processor (nil with traces off);
  - joins the `http.client` group with a `func(*http.Client)` that wraps the client's transport (`HTTPTransport`): each request records a span and is logged, inside that span;
  - offers `GRPCClientHandler` for the calls to plugins, `End(span, err)`, and `WithTrace(ctx, logger)`, which adds `trace.id`/`span.id` to a log line.

### Commands and use cases

- **`internal/cmd`:** each command is a handler (`run`, `validate`, `vocabulary`) that calls `app.Execute` with a sub-function (`runWith`, `validateWith`, `vocabularyWith`) and its use case; `run` and `validate` add the engine. The sub-function prints the use case's result.
  - `sourceFlags` (`--config`, `--set`) and `engineFlag` (`--engine`) are bound on every command that reads the configuration; `targetFlags` (`--repository-*`, `--parameter`, and the `engineFlag`) on `run` only. `repositoryFlags.bindKind` defines `--repository-kind` once, for `targetFlags` and `vocabulary`. Their `config.Option`s come after the source flags', so they win over `--set`.
  - **`vocabulary.go`** (`NewVocabularyCmd`): the graph is the base graph plus `vocabulary.NewFxOptions()` (the plugins and the use case; no engine, no godog). `vocabularyWith(ctx, out, uc, fs, o)` encodes the document (JSON indented, HTML escaping off; YAML with `go.yaml.in/yaml/v3`, indented by two) and writes it to the file through the injected `afero.Fs`, to the output, or, for a page with no file, to `serve`: a `net/http` server on `--addr` that shuts down on the command's cancellation, on a `context.WithoutCancel` with a 5s timeout.
  - **`web`** renders the page: `web.Render(w, doc)` embeds `index.html.tmpl`, `app.js` and `app.css` (`//go:embed`) and fills the template with the CSS and script inline and the document as JSON in `<script id="vocabulary" type="application/json">`. `<`, `>`, `&` and `/` are escaped in it, so the page holds no literal URL or `</script`. Go writes only the header's chips (version, repository, engine); the browser draws everything else from the embedded document, including the JSON and YAML downloads (the page's own YAML writer, not the CLI's). Its errors start with `web:`. A test checks the page holds no external reference (`http(s)://`, `<link`, `src=`, `@import`, `url(`).
- **`internal/usecase`:** `usecase.UseCase[R, O]` is the one contract; each use case is in `internal/usecase/<name>`, with its `Request`/`Result` and a `NewUseCase`.
  - The run use case hands its request to the orchestrator.
  - The validate use case parses with the same `language.Parser` and `orchestrator.Discovery` as the orchestrator, and takes the `plugin.Registry` (its `NewFxOptions` includes `plugin.NewFxOptions()`, so the plugins start with the application). `checkSteps` passes every step to `Registry.Check` and, when the selected engine is not the repository's own CI, reports each step that `integration.GitOnly` matches. `validateWith` indents each further line of a feature's error under it.
  - **`usecase/vocabulary`** builds the [vocabulary document](#the-vocabulary-document): `api.go` holds `Request` (empty), `Result = Vocabulary` and the document's types with their json and yaml tags; `use_case.go` returns `ErrNoEngine` when `Configuration.Engine()` finds none, takes Hecate's sentences from `integration.Sentences(engine.IsRepository())`, the plugins' from `Registry.Sentences()`, the dynamic values from `runtime.DynamicValues()`, and sorts them; `types.go` holds each built-in type's description and schema (`status` from `service.Statuses`) and `customSchema(config.Type)`. `NewFxOptions` is `plugin.NewFxOptions()` plus the use case.
    - Its tests validate the output against the JSON Schema (with `github.com/santhosh-tekuri/jsonschema/v6`, a test-only dependency), and keep the golden `testdata/sample.yaml`, regenerated with `go test ./internal/usecase/vocabulary -run Sample -update`; the page's tests render that sample.
  - The validate and vocabulary use cases are the only importers of the integration root outside `internal/integration`.

### Engine (`internal/engine`)

`engine.NewFxOptions` composes the language `Parser`, the orchestrator and the executor.

- **`orchestrator`** decides how paths run.
  - A `Discovery` (`NewDiscovery(fs, tp)`) resolves paths into units (`orchestrator.Unit`).
  - `Run` parses every feature before anything runs, writes the scenario logs, and hands each unit to the executor as one execution.
- **`executor`** runs a collection of `language.Feature`s as one Gherkin execution on `cucumber/godog`.
  - It handles the execution's hooks (before/after scenario and step), logs and concurrency, and knows nothing of books.
  - It sets each scenario's deadline when the scenario starts, and lifts it for the AfterScenario hooks, which run on a ctx cut from the run's cancellation.
  - Once the ctx is cancelled, a scenario that has not started is recorded as `OutcomeSkipped`, with no log and no hook.
  - With no sentences wired into it yet, every scenario errors with `executor.ErrNotImplemented`.
- **`language`** is the Gherkin model only: `Parser` (`NewParser(fs, tp)`) parses `.feature`/`.gherkin` files with `cucumber/gherkin`.
  - A `language.Feature` is a file's contents and its pickles.
  - A `language.Scenario` is a `*messages.Pickle` plus its `Source` (book and path).

### Contracts (`internal/integration/service`)

One file per role. Every method receives typed values (see the binder below):

- **`Repository`** (`repository.go`) is the one Git host:
  - the project and the branch in context (created lazily): `Branch`, `NewBranch`, `NewBranchMatching(ctx, step.Glob, base)`;
  - the merge request and staged changes: `FileIsStagedWith`, and `VersionIsStaged(ctx, eco, path, version)` for every version-staging sentence (`Ecosystem` is `npm`, `maven`, `go` or `go toolchain`; an empty path is the root manifest);
  - the Git events: `CommitIsPushed`, `MergeRequestIsOpenedInto`.
- **`Engine`** (`engine.go`) runs workflows: `UsingWorkflow(ctx, step.Glob)`, the starts on a branch or a commit and `UserTriggersJob` (each taking `[]service.Variable`, nil without a table), and every expectation (`service.Status`, `[]string` artifacts, `[]service.JobRow`, `*regexp.Regexp`), with the negated ones `NoJobShouldExist`, `JobLogShouldNotContain` and `JobLogShouldNotMatch`.
- **`GitEngine`** embeds `Engine` for the repository's own CI. It adds `WorkflowIsStartedOnMergeRequest`, `WorkflowShouldBeTriggered` and `NoWorkflowShouldBeTriggered`. Argo Workflows is a plain `Engine`.
- **The roles** (`state.go`) are the parts of the scenario's State each provider sees:
  - `RepositoryState` (`WithGitRef`): the repository records a `step.GitRef` (branch, commit, `MergeRequest{ID, URL}`, last Git event and its time);
  - `EngineState` (`GitRef`, `WithWorkflow`): the engine reads the GitRef and records the `step.Workflow{ID, URL}`;
  - `CIState` is both, for the repository's own CI.
- **`status.go`** is the status model: `Status` (its `UnmarshalText` is `ParseStatus`, so a `{status}` converts with no decoder), `ParseStatus`, `Reached(got, want)`, `Finished(st)`, `StartMode`. `Statuses` and `StartModes` list every value, and `ParseStatus`/`ParseStartMode` check against them, so each list is the one source.
- **`tables.go`** holds the table schemas: `Variable`, `JobRow`, their columns (`VariablesTable`, `ArtifactsTable`, `JobsTable`), and `ReadVariables`/`ReadArtifacts`/`ReadJobRows`. They fail with `step.ErrTable` on a missing table or header. The binder uses them as decoders; providers never read a table.
- **`mock/`** (`servicemock`) holds `MockBased{Repository,Engine,GitEngine,RepositoryState,EngineState}`.

### Service building blocks (`internal/integration/service/lifecycle`, `service/expect`)

The rules every built-in provider shares, so a provider implements only the calls to its service. `lifecycle` is one package; its names carry what they are, so none repeats the package (`lifecycle.Undo`, `lifecycle.Runs`).

- **`lifecycle.Worktree`** (`worktree.go`, `staging.go`) implements every repository sentence except `Project`: the branch in context (lazy), the merge request, staging and the manifest editors, the one commit, and the recorded `GitRef`.
  - It works on a `lifecycle.WorktreeHost` (`Require`, `BranchExists`, `MergeRequest`, `OpenMergeRequest`, `Read`, `Commit`); `Read` fails with `lifecycle.ErrNotAFile` for a path that is not a file. `lifecycle.NewWorktree(host, state, lifecycle.WorktreeConfig)` builds it.
  - Hosts that guard each file, such as GitLab, add an optional `lifecycle.WorktreeStater`.
  - `branchname.go` names a new branch from a glob (`ErrInvalidBranch`); `CommitMessage` and `MergeRequestTitle(source, target)` are the texts every Git provider uses.
  - The CI asks it `RequireBranchCreated()`.
- **The manifest editors** (`manifest.go`, `manifest_gomod.go`, `manifest_maven.go`, `manifest_npm.go`) are `lifecycle.ManifestEditor` values: `NPMVersionEditor` (package.json), `MavenVersionEditor` (pom.xml), `GoVersionEditor`/`GoToolchainEditor` (go.mod). Each changes one version and leaves the rest of the file unchanged; they fail with `ErrNoManifestVersion` or `ErrInvalidManifest`.
- **`lifecycle.Runs[ID, T]`** (`runs.go`, `runs_start.go`) locates the run the expectations refer to, and is `expect`'s `Locator`. ID is `int64` for GitLab and GitHub, and the workflow name for Argo.
  - It covers `UsingWorkflow` (an empty glob selects every run), `Started`, `Expect`, `Require`/`Current`/`Known` and `GitRef`.
  - `lifecycle.NewRuns(recorder, …)` builds it from a `lifecycle.RunRecorder` (`Require`, `Record`, which pushes the run's undo), for an engine Git events never start; `lifecycle.NewRunsWithFinder(finder, …)` from a `lifecycle.RunFinder` (`Search`, `Find`, returning `[]lifecycle.RunCandidate[ID]`), for a Git engine. Both take a `lifecycle.RunsConfig`.
  - `Runs.One(names)` picks the one workflow a start could start, failing with `ErrNoWorkflowMatches` or `ErrAmbiguousWorkflow`.
  - The start rules:
    - `StartBranch(tree, defaultBranch)`: the recorded branch, else the default once no new branch is pending (`lifecycle.PendingBranch`, which `Worktree` is); without a branch it fails with `ErrNoStartBranch`.
    - `StartCommit()`, and `CheckHead` (`ErrCommitNotHead`).
- **`lifecycle.Undo`** (`undo.go`) holds what one scenario's provider must undo. A provider pushes an undo when it creates something: `Push` for what is always undone (a branch, a run), `PushMergeRequest` for a merge request. `Run(ctx, lifecycle.UndoOptions)` runs them last first, at most once each, joining their errors, and skips the merge requests unless `UndoOptions.MergeRequests`.
- **`expect.Expectations[ID]`** (`service/expect`; `expect.New(prefix, locator, src, opts...)`) implements every workflow and job expectation: status, duration, the jobs table, existence, logs, both forms of each negation, and `Workflow`/`NoWorkflowShouldBeTriggered`. An expectation that does not hold fails with `expect.ErrNotMet`.
  - It reads, by run ID, through an `expect.Source` that the provider implements (`Run`, `Jobs`, `Log`, `Match`), in the neutral `expect.Run`/`expect.Job` model, so providers differ only in how they read.
  - It waits with `watch.Await`; a negated expectation holds when the watch expires.
  - A provider declares what it lacks with `expect.WithoutStatuses`/`expect.WithoutStages`.
  - `AwaitArtifacts` serves the workflow artifact sentences.
  - `expect.Job.Key` carries a non-numeric ID (Argo's node IDs).
  - `UserTriggersJob` (`actions.go`) waits until the named jobs are WAITING, then hands them to the source if it is an `expect.JobTrigger`: GitLab plays them, GitHub approves them, Argo sets outputs and resumes. `expect.WithoutTriggerVariables` rejects variables at once (GitHub).

Errors carry their package's prefix: `service:`, `lifecycle:`, `expect:`, `runtime:`.

### Integration (`internal/integration`)

The root holds the language and binds it.

- **`vocabulary.go`** declares every method's sentence (`sentence*`, unexported) as a `sentence{text, keyword, description, example, table}`: `text` is the expression, such as `job {string} should take at most {duration}`; `keyword` the usual Gherkin keyword (Given, When or Then; a hint, godog accepts any); `example` a step as written, without its keyword, any block on the next lines indented by two spaces; `table` the columns of its `{table}`. It also holds the decoders (`decoders()`): `service.ReadVariables`, `ReadArtifacts` and `ReadJobRows`, each a `runtime.WithDecoder`. A `{status}` needs none: `service.Status` implements `UnmarshalText`.
  - `gitBindings` declare the three `GitEngine` sentences once, each with how it binds on a `GitEngine`; `bindToEngine` binds them from it, to `ErrNotGitEngine` on another engine, and `GitOnly` matches a step's text against them, for validate.
  - An action that can pass variables has two sentences, `sentence<X>` and `sentence<X>WithVariables`, bound to the same method: the first through `withoutVariables` (or a closure), which passes nil.
  - `versionIsStaged`/`versionInIsStaged` map each staging sentence to `VersionIsStaged` with its ecosystem.
  - `TestSentenceDeclarations` parses each declaration's keyword and example as a scenario with gherkin, and runs it through the real binder and decoders against a mock `GitEngine`: the example must convert, its block must be there exactly when the sentence takes one, and the method must be called once.
- **`catalog.go`** is the vocabulary without godog, for the vocabulary use case: `Sentences(gitEngine)` returns `[]Sentence{Keyword, Text, Description, Example, Expression, Columns}` from `coreSentences` plus, when `gitEngine`, `gitBindings`. A test checks `Sentences(true)` is exactly what `bindToRepository` and `bindToEngine` bind. A `Column{Name, Required, Type}` is typed `enum:AUTO,MANUAL` for `start` (from `service.StartModes`), `status` for `status`, and `string` otherwise.
- **`initializer.go`**: the `Initializer` gives each scenario:
  - a `runtime.State` (`runtime.NewState`), sealed except while a step runs;
  - a `runtime.Binder` with the decoders, the dynamic values' resolver and the State's step scope (`Open`/`Seal`);
  - one `builtin.Driver` from the `builtin.DriverFactory`, every sentence bound to it with one `sc.Step` line;
  - with the driver, an AfterScenario hook that calls `Driver.Cleanup` on a ctx cut from the scenario's cancellation, with `lifecycle.UndoOptions{MergeRequests: execution.post_execution_cleanup.enabled}`; a failure fails the scenario as `integration: cleanup: …`;
  - the plugins' sentences (`plugin.Registry`).

  A scenario that cannot be bound fails before its first step, with the cause. When the driver cannot be built, nothing is bound to it and no cleanup hook is registered.
- **`runtime`** is how a step runs (`binder.go`, `declaration.go`, `capture.go`, `decoder.go`, `godog.go`, `format.go`; dynamic values in `resolver.go`, `dynamic.go`, `data.go`, `run_context.go`; `state.go`). It is generic: what is service-specific is injected.
  - `Declaration` (`Parse`, `Declare(expression, types)`) builds the anchored regular expression from the expression's words, with one capture group per parameter (`capture.go`: the pattern, where a dynamic value may be, and the converter of each parameter type). `{docstring}` and `{table}` capture nothing: they stand for the step's colon. `Declare` fails on a parameter type with no capture.
  - Custom placeholders: `Declare` resolves each in `types`, a `map[string]runtime.Custom{Base, Check}`; its base (`string`, `int`, `float`, `bool` or `enum`) gives the pattern, the fill mode and the conversion, and `Check` (required) runs on the converted value in `Declaration.Values`, after the dynamic values are filled. An undefined name fails as `runtime: "<text>": {name} is not a type the configuration defines`. `Parse` passes no types, so Hecate's own sentences cannot use one. `CheckCustom(captures)` checks the literal custom values of a step's captures, skipping those that hold `{{`, for `validate`.
  - `Binder` (`NewBinder(resolver, opts...)`, `Bind`/`MustBind`, `StepFunc`) gives godog a step function that takes only strings and the block (`godog.go` converts a godog table or doc string to `step.Table`/`step.DocString`), fills each value through the `Resolver`, decodes it (`WithDecoder`) or converts it (`step.Convert`) to the function's parameter, and calls it inside the step scope (`WithStepScope`).
  - A value that does not convert or decode fails the step as `{placeholder}: …` before the function runs. A parameter takes a value of its own type, of the same basic kind (an `int64` to an `int`), or, from a string, a type that unmarshals text (`step.Glob`, `service.Status`). A defined type other than the value's, such as a named string, needs a decoder or `UnmarshalText`; `Bind` refuses one with neither.
  - `Format` writes a value back as a step would write it, so it converts back to the same value; templates see shared values written this way.
  - `DynamicValues()` lists every field the template data has, with its description, by running the real `data()` on a source where every namespace is filled (`<name>` and `<key>` stand for map keys); a test checks each path has a description and none is unused.
  - Dynamic values: `NewResolver(source, rc)` returns the `Resolver`: `text/template` with `missingkey=error`, the parse tree checked for logic and functions outside the allowed set, parsed templates cached. `RunContext` (`NewRunContext(cfg)`, provided by the graph) is what every scenario of a run reads alike: the parameters, `Configuration.Public()`, the repository and the engine. The template data comes from the State's public reads; a namespace not produced yet is absent, so using it fails, naming it.
  - `State` (`NewState()`) is the scenario's State, the one implementation of the roles and of `step.Values`: values normalised and cloned in and out (`step.Normalize`/`step.Assign`; keys must be identifiers, `step.ErrKey`). A value set as a named string or int is kept as a `string` or `int64`, so `Get` gives it back to a named type only through `UnmarshalText`. A write while no step runs fails with `runtime.ErrSealed`.
  - It shadows the standard library's package; alias one of them in a file that needs both.
- **`builtin`** holds the built-in providers, compiled in and run in process.
  - `NewFxOptions` provides one `newDriverFactory(cfg, hc)`. It has one switch on the repository kind, which builds that Git host's client on the graph's `*http.Client`, and one on the engine kind; it fails with `builtin.ErrNoRepository` when no repository is configured, and on an unknown repository or engine kind, naming it (`builtin: repository: unknown kind "…"`, `builtin: engine "…": unknown kind "…"`); no kind falls back to another. No client is in the graph.
  - `driver.go` defines `Driver`: a `service.Repository`, a `service.Engine` and `Cleanup(ctx, lifecycle.UndoOptions)`, in one value. Each scenario's driver is:
    - the provider's `CI` for `$ref: repository`, or when no engine is selected;
    - otherwise, the provider's `Repository` paired with Argo (`simpleDriverImplementation`, not a `GitEngine`), whose `Cleanup` undoes the engine's runs, then the repository's. The Argo client is built once per run; each scenario gets its own engine.
- **Git providers** (`builtin/gitlab`, `builtin/github`):
  - `Repository` (`NewRepository(client, state)`, `repository_*.go`) is a `lifecycle.Worktree` over the provider's `host`, with the client and a private `State`, which holds the project (`requireProject()`) and the `lifecycle.Undo`. `Cleanup(ctx, opts)` runs that stack.
  - `CI` (`NewCI(client, state)`, `engine_*.go`) is the `service.GitEngine`. It embeds `*Repository`, `expect.Expectations[int64]` and `*lifecycle.Runs[int64, search]`, read through its `source` and `finder`, so it shares the repository and its cleanup by construction.
  - GitLab holds client-go's `*gl.Client`; GitHub holds go-github's `*gh.Client` (`github.com/google/go-github/v93`).
  - The undos: delete the new branch, close the merge (pull) request, cancel a pipeline or run that has not finished.
- **Argo** (`builtin/argo`) is an engine only (`NewEngine(client, state, refParameter, workflows)`). `workflows` is the UI's URL of the namespace's workflows (`<url>/workflows/<namespace>/`), which a workflow's URL extends.
  - It submits a WorkflowTemplate with the recorded branch or commit SHA in `refParameter`.
  - It reaches the Argo Server's REST API through its own `argo.Client` (`HTTPClient`), because the Go SDK would pull in Kubernetes.
  - Steps are the nodes that run (pods, suspends, retries). A suspend with no duration is a MANUAL step.
  - Logs come from the step's pod, named as Argo names it (`podname.go`).
  - `Cleanup` stops the workflows it submitted that have not finished (`Client.Stop`).
- **`plugin`** is Hecate's side of the extensions, which run over HashiCorp go-plugin against `plugin-sdk` (see [Plugins](#plugins-internalintegrationplugin)).

### Plugins (`internal/integration/plugin`)

The plugin's side, what a plugin author imports, is the `plugin-sdk` module ([plugin-sdk/README.md](../plugin-sdk/README.md)).

- **`internal/integration/plugin`** is Hecate's side, and owns the client. `GrpcBasedExtensionFactory.New` starts the binary, with none of Hecate's environment, shakes hands with `protocol.Handshake`, then calls its `Configure` RPC (which calls the plugin's Factory). It returns an `Extension` whose `Execute` invokes `Request.Method`.
- **`GrpcRegistry`** (`registry.go`) is the `plugin.Registry`, built from the declared `plugins`:
  - It resolves each plugin's file when the graph is built.
  - It turns `cfg.Types` into `runtime.Custom`s (`customTypes`): `string` becomes `{string}`, or an `enum` of its values when it has `enum`; `integer` `{int}`, `number` `{float}`, `boolean` `{bool}`; each with its `Type.Checker()`.
  - On fx start, it starts every plugin in name order and reads its sentences (`Capabilities`, with each one's description and example). Each expression becomes a `runtime.Declaration`, declared against those types. A sentence claimed twice, a parameter type Hecate cannot capture, a custom type the configuration does not define or a plugin that doesn't start fails the start, after closing the plugins already started. On fx stop, it closes them.
  - `Check(text)` runs the first plugin sentence that matches a step's text through `Declaration.CheckCustom`, for `validate`; `Sentences()` returns them as `plugin.Sentence{Plugin, extension.Capability}`, for the vocabulary.
  - `plugin.NewFxOptions()` is included by `integration.NewFxOptions()` and by the validate and vocabulary use cases; a graph includes it once.
  - `BindTo` binds each sentence in every scenario with the scenario's `runtime.Binder` (`StepFunc`): it fills and converts each value and calls `Execute` with the operation, those values and the State's snapshot. It applies the response's changes to the State, in order, before the step ends; then the response's `Error` fails the step.
- **Plugin traces are relayed through Hecate** (the plugin's half is in the SDK's [Protocol](../plugin-sdk/README.md#protocol)):
  - When Hecate records traces, its telemetry provides a `telemetry.Relay`. Before `Configure`, the client serves the OTLP `TraceService` on a go-plugin broker ID (`trace_relay.go`) and sends that ID in `ConfigureRequest.trace_broker_id` (0 means traces are off).
  - Hecate converts the received OTLP spans and hands them to its own batch processor, so they are exported, flushed and formatted together with its own spans, on the console too.

## CI

`ci.yaml` calls `.github/workflows/cli.yaml` (see the root [CI](../README.md#ci) for when): lint with a tidy check; tests on Ubuntu and macOS; static binaries for macOS and Linux on amd64 and arm64, cross-compiled on Ubuntu, each checked to link no testify; a smoke run of each binary on its platform (Ubuntu, Ubuntu arm, macOS on Apple silicon and Intel, Amazon Linux 2023 on both architectures: `version`, then `validate` of the integration tests' book); a CycloneDX SBOM per binary. The integration tests run on Ubuntu only. macOS binaries are not signed yet.
