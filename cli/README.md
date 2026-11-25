# Sauron CLI

The `sauron` binary (`github.com/delfimarime/sauron/cli`). What Sauron is, the other modules and the glossary are in the root [README](../README.md); the rules this module follows are in [CONSTITUTION.md](CONSTITUTION.md), on top of the root [CONSTITUTION](../CONSTITUTION.md).

## Layout

- `cmd/main.go` is the entry point; everything else is under `internal/`: `app`, `cmd` (with the page's `web`), `service` (the service layer: its contracts, with `service/discovery` and `service/execution`), `usecase` and `integration` (with `runtime`, `service`, `plugin` and `builtin`). See [Architecture](#architecture).
- `api/vocabulary/<version>/vocabulary.schema.json` is the JSON Schema of the [vocabulary document](#the-vocabulary-document), one directory per `apiVersion` (`v1alpha1`).
- It builds against the sibling `plugin-sdk/` (see the dependency rules in the root [Constitution](../CONSTITUTION.md)), so `go install …/cli/cmd@version` does not work; `make cli/build` is the build.

## Commands

Run them from the repo root (the root `Makefile` delegates to `cli/Makefile`):

```sh
make cli/build              # bin/sauron with ldflags (package.json version + VERSION_SUFFIX, git hash)
make cli/test               # go test -race ./...
make cli/cover              # coverage profile + total (mock packages are left out)
make cli/lint               # golangci-lint 2.14.0
make cli/dist               # bin/<GOOS>_<GOARCH>/sauron for one platform (GOOS, GOARCH default to the host's); static, no cgo
make cli/sbom               # CycloneDX SBOM of that platform's binary in cli/sbom/ (trivy 0.76.2)
make cli/scan               # that SBOM scanned by trivy; fails on a HIGH or CRITICAL vulnerability
```

To run a single test: `cd cli && go test -race -run 'TestRunUseCaseExecute$' ./internal/usecase/`.

## Using Sauron

### Commands and flags

- `sauron run <path> <report-dir>` runs the scenarios of one feature file or book (see [Units of test](#units-of-test)), writes their report to `<report-dir>` (see [Report directory](#report-directory)) and shows its progress as a table on the error output while it runs (see `--progress`). At the end it prints, on the output, the table of every scenario that finished, in the order written (`NAME`, `FEATURE`, `GROUP`, `STATUS`, `STEP`, `AGE`), then `Failures:`, each failed scenario's row with where it stopped (`Setup:`, the step with its keyword as written, or `Cleanup:`) and its error, then the totals and `Report: <report-dir>`. That output is for people and never has colour; scripts read the report's `overview.yaml`. It exits non-zero when a feature file did not pass. A run that fails as a whole prints what ran, then fails; it prints nothing when no scenario finished.
  - `--progress auto|live|append|none` (`auto` by default) chooses the progress: `append` writes the table once, then a scenario's row only when a scenario's status changes (a step change alone writes nothing), and the footer after each finished scenario and every 60s while nothing else was written, so a long wait never leaves the log silent (a started scenario is at its first step, and the steps godog skips after a failure leave `STEP` at the one that failed); `live` redraws the table in place on the error output: the header, the scenarios still to finish and the footer stay at the bottom, redrawn on each change and each second, a finished scenario leaves them for the scrollback with its error block, a log line is printed above them, a narrow terminal shortens `NAME` first and then cuts each line, a short one gives up the pending scenarios first, then the running ones, then the header, and counts what it hides (`... 1 running, 4 pending hidden`), never the footer, and the table is erased before the output is printed; `auto` is `live` when the error output is a terminal, `CI` is not set and `TERM` is not `dumb`, and `append` otherwise; `live` falls back to `append`, silently, in the same cases; `none` writes nothing.
- `sauron validate <path>` checks the feature files of one feature file or book before anything runs, one verdict per feature file (`ok` or `invalid`). It calls no Git host or engine and needs no credentials, but it launches every declared plugin to read its sentences (it sends no settings and never calls `Configure`), so the plugin binaries must be there. It reports:
  - a file that does not parse;
  - each Git-only step, when the engine (the default one, or `--engine`) is not the repository's own CI;
  - each literal value that its placeholder's type refuses, whatever the type (built-in or [custom](#custom-placeholders), in Sauron's sentences or a plugin's), with the message the step would fail with when it runs (`validate: line 2: scenario "y": "deploy to \"Prod\"": {environment} "Prod": does not match ^[a-z]+$`). A value holding a dynamic value (`{{ }}`) is not checked. A step no sentence matches is not reported.

  It exits non-zero when a file is invalid. A plugin that does not start, or whose sentence names a type the configuration does not define, fails it (`plugin "<p>": sentence "<s>": runtime: "<s>": {<name>} is not a type the configuration defines`).
- `sauron vocabulary [file]` (alias `vocab`) shows what scenarios can be written with the configured repository, engine and plugins: see [The vocabulary](#the-vocabulary). It needs no credentials and sends the plugins no settings either.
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

### Units of test

`run` and `validate` take one path: a **feature file** (`<feature>.feature`) or a **book** (`<book>/<feature>.feature`).

- **A feature file** must end in `.feature`; any other file is an error. Its scenarios' reports go to `<report-dir>/<feature>/<scenario>/`.
- **A book** is a directory of tests: the `.feature` files directly inside it. Its subdirectories and other files are ignored, and a book with no feature file is an error. Its scenarios' reports go to `<report-dir>/<book>/<feature>/<scenario>/`.
- **Each feature file is a unit of its own** with its own verdict: it passes when every one of its scenarios passes, and the run passes when every feature file does.
- **Scenarios in no group run in parallel**, at most max(N - G, 1) at once, N being `execution.concurrency` lowered to the selected engine's `concurrency` when set and G the number of groups in the run: they ask for that many of the N permits after the groups, and hold them from when they get them until the last of them ends, and a group's permit is not lent to them once the group ended. While they wait their scenarios show `Waiting`, and when the run is drained or cancelled before they have their permits, they are skipped without running. Each row of a Scenario Outline is a scenario of its own. No order is guaranteed, and scenarios of one feature file may overlap, so they may not assume an order or share what one leaves behind.
- **A group runs one scenario at a time.** A scenario tagged `@sauron_group_<name>`, on its Feature, a Rule, the Scenario or Outline, or an Examples table, belongs to the group `<name>`. A group's scenarios run one after another in the order written, across the feature files of the run (the files in path order), and the group holds one of the N permits for its whole life. The permits are asked for first come, first served, the groups first, in the order of their names, then the scenarios in no group: while a group waits its scenarios show `Waiting`, and when the run is drained or cancelled before the group has its permit, its scenarios are skipped without running. A scenario in two different groups is an error, and so is a group name with a `,`, a `~` or a `&&` (godog would read the tag filter as an expression): `run` fails before any scenario runs, and `validate` reports it for its file.
- **Results and the report keep the order written**, groups or not.

### Report directory

`run` writes its report to `<report-dir>`, its second argument: a folder that does not exist is made, with its parents, and one that is not empty, or an empty `<report-dir>`, is refused before anything runs. The files are rewritten as the run goes, so a run that stops leaves what it reached.

```text
<report-dir>/
├── overview.yaml                     RunReport
├── traces.jsonl                      the spans of no scenario's trace
├── logs.jsonl                        the log lines of no scenario's trace
└── [<book>/]<feature>/<scenario>/
    ├── overview.yaml                 ScenarioReport
    ├── bdd.txt
    ├── traces.jsonl                  the spans of the scenario's trace
    └── logs.jsonl                    the log lines of the scenario's trace
```

- **`overview.yaml`** (`apiVersion: sauron.delfimarime.github.io/v1alpha1`, `kind: RunReport`): the run's id, the CLI's version and commit, `status` (`running` until the run ends, then `finished`), `drained` and `drainedAt`, the `verdict` once it finished (`failed` when a scenario did not pass, the run failed or a report file could not be written, `passed` otherwise), the run's error (a report file that could not be written included), its times, the configuration without its secrets, the plugins (name and file), the totals, and every scenario in the order written with its feature file and line, group, folder, outcome and reason. This is what a script reads; the output is for people.
- **A scenario's `overview.yaml`** (`kind: ScenarioReport`): its name, feature file and line, tags, group, `status` (`pending`, `waiting`, `running`, `finished`), outcome, reason (`undefined`, `timed-out`, `no-steps`, `cancelled`, `drained`), error (when it failed or errored), when it waited, started and finished, its duration and trace id, where it ran in the engine, and each step with its keyword as written, its text, status, duration and error. Where it ran is each key left out until a step learns it: `branch`, `commit`, `mergeRequest` (`id`, `url`), `gitEvent` (`push` or `merge_request`) and `gitEventAt`, and `workflows:`, every run the scenario started or found, in order, each `{id, url}`. They are written within a second of a step changing them, and again when it ends, so a run's URL is there while the step that found it still waits on it. Times are UTC.
- **`bdd.txt`**: the scenario as written, each step that ran with its status and duration, then its table or doc string and its error; `Setup` when the scenario failed or errored before any step ran, whether or not it started (its steps are then all skipped), `Cleanup` when it failed or errored after its last step passed; then the outcome.
- **`traces.jsonl`**: OTLP JSON Lines, one span per line with its resource and scope, ids in hex, as a collector reads them (see [Telemetry](#telemetry)). A scenario's file holds the spans of its trace, its plugins' among them, from its start to its end; the root's holds the others: the command's span, `discover`, `parse`, and whatever ended before the run started (the plugins' launch). Each line is written as its span ends.
- **`logs.jsonl`**: the log lines as on stderr, ECS JSON Lines, at `log.level`, with the configuration's secrets masked as `***`. A scenario's file holds the lines that carry its `trace.id`, the root's the others; the lines logged before the run's file opens are not written (see [Telemetry](#telemetry)).
- **The folders** are named after the feature file and the scenario: every run of characters other than letters, digits, `-`, `_` and `.` becomes one `-`, and a name is cut to 100 bytes. A folder whose path is another's, letter case aside (another row of an outline whose name has no placeholder, say), gets `[2]`, then `[3]` and so on, in the order written.
- **Nothing that may be secret is written:** no parameter, not even its name; the configuration without tokens, passwords or plugin settings; errors, and the spans' status, attributes and exceptions, with the configuration's secrets masked as `***`; a span's `url.full` without its query.
- **A file that cannot be written fails the run**, once it ran, and changes no scenario's outcome.

### Configuration

**The file** opens with a header, and every setting goes under `spec`:

```yaml
apiVersion: sauron.delfimarime.github.io/v1alpha1
kind: Configuration
spec:
  repository:
    kind: gitlab
    url: https://gitlab.example.com
    token: glpat-…            # prefer SAURON_REPOSITORY_TOKEN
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
  home: ~/.sauron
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

- A missing or other `apiVersion` or `kind` is an error naming the expected value (`config: invalid: <file>: apiVersion "<got>" is not sauron.delfimarime.github.io/v1alpha1`, `… kind "<got>" is not Configuration`).
- A top-level key other than `apiVersion`, `kind` and `spec` is an error (`… <key> is not apiVersion, kind or spec: every setting goes under spec`); `spec` must be a mapping. A header with no `spec` gives the defaults.
- The header and the `spec` level exist only in the file. Every key path in this README (`execution.scenario_timeout`, `types.<name>`) is relative to `spec`, and is the path the environment and `--set` use.

**Sources**
- `--config` names a file, and `--set key=value` overrides single keys, with no `spec.` prefix (`--set execution.scenario_timeout=45m`); the `run`-only flags win over `--set`.
- Environment variables use the `SAURON_` prefix: the binary's name in upper case (`SAURON_EXECUTION_SCENARIO_TIMEOUT`). They override only keys the file or the defaults already have, so they cannot declare a custom type or a plugin by themselves; `--set` can.
- `run`, `validate` and `vocabulary` each load the configuration once, in the command, before anything else starts; `version` loads none. A bad `--config`, override or value is one error line on the standard error, with no event log of the application's graph.
- An unknown key is rejected.

**Requirements per command:** loading checks only the structure (the header, the types of values, the kinds, `$ref`, URLs, the engine selection, the custom types and the plugin declarations). What a command needs beyond it, it declares, and only that is checked.
- `run` declares the credentials: the repository's token. Without one it fails with `config: invalid: repository: a token is required: set repository.token, --repository-token or the REPOSITORY_TOKEN environment variable`. An engine's token stays optional.
- `validate` and `vocabulary` declare none: a repository with no token loads and runs.

**Types of values:** a value in the file must have the YAML/JSON type its key declares; nothing is converted.
- Refused: a scalar for a list (`enum: dev`), text for a number or a boolean (`concurrency: "2"`, `enabled: "false"`), a number or a boolean for text (`url: 7`, `pattern: true`), a fraction for an integer (`concurrency: 2.5`), a mapping for a list, a list for a mapping (`types: [a]`), a duration written as a number (`scenario_timeout: 20`), and a key with no value (`token:`), except inside a plugin's `settings`.
- The error is the decoder's, naming the key path and the expected type: `config: invalid: <file>: decode: … 'types[x].pattern' expected type 'string', got unconvertible type 'int'`, `'execution.concurrency' 2.5 is not an integer`. A key with no value is named by its path in lower case: `types.x.minlength has no value`.
- Environment variables and `--set` are text by nature and are parsed to the key's type (a number, a boolean, a duration, a list split on commas). Text that does not parse is an error naming the key and the type: `'execution.concurrency' cannot parse value as 'int'`.

**`repository`:** exactly one, with `kind` (`gitlab` or `github`), `url` and `token`; only `run` requires the token ([Requirements per command](#configuration)).
- Overridden by `--repository-{kind,url,token}` and `SAURON_REPOSITORY_*`.
- GitLab with no `url` is gitlab.com.
- GitHub with no `url`, `github.com` or `api.github.com` is the public service; any other url is GitHub Enterprise.

**`engines`:** named. Each engine is either:
- `$ref: repository`, the repository's own CI; or
- `kind: argo-workflows`, with a required `url`, `namespace` and `refParameter` (the template parameter that receives the branch or commit SHA), and an optional `token`.

Any engine may set `concurrency` (optional, at least 1; unset adds no cap): when it is the selected engine, the run's N is lowered to it, so no more scenarios than that run at once (for example `argo: { concurrency: 1 }`).

**Which engine runs:** the scenarios of a command run on one engine.
- Any engine may say `default: true` (false when absent); at most one may.
- The engine is the one `--engine <name>` names (it must be configured), else the default. A single engine is not the default unless marked.
- With neither, the repository's own CI runs.

**`execution`**
- `concurrency`: the run's permit count N (default 1; 0 or below means one per CPU, `GOMAXPROCS`), lowered to the selected engine's `concurrency` when that key is set (optional, at least 1). A [group](#units-of-test) holds one permit for its whole life.
- `logs.max_size` (default 64MiB): the most one job log file may hold; a log over it fails the step with `job <name> log: more than execution.logs.max_size (<n> bytes)`.
- `poll.initial` and `poll.max` (default 1s and 5s): how often a waiting step probes. The first probe is immediate, the interval doubles up to `max`. It drives the expectation waits and the `pull_wait` waits.
- `scenario_timeout`: how long a scenario may take (default 30m).
- `post_execution_cleanup.enabled` (default true): whether the merge requests a scenario opened are closed once it has run; one it names with `the merge request {int} is open` is never closed. The rest of the cleanup always happens, passed or failed, timed out or interrupted: the new branches are deleted, and unfinished pipelines, workflow runs and Argo workflows are cancelled or stopped. A commit on an existing branch is never undone.

**Parameters:** a run's own values, which scenarios read as `{{ .Parameters.<name> }}`.
- Given with the repeatable `--parameter name=value`, or `SAURON_PARAMETER_<NAME>` (the name arrives in lower case); the flag wins.
- A name is letters, digits and underscores. They are never in the configuration file: a `parameters` key under `spec` is rejected.

**`log.level`:** default `info`; env `SAURON_LOG_LEVEL`. At `debug` the log also shows fx's own events.

**`home`:** Sauron's own directory; default `~/.sauron`; env `SAURON_HOME` (the binary's name, upper case, then `_HOME`). A leading `~` is expanded.

**`plugins`:** every plugin must be declared, by name:

```yaml
apiVersion: sauron.delfimarime.github.io/v1alpha1
kind: Configuration
spec:
  plugins:
    auditor:
      file: auditor.plugin   # absolute, or relative to <home>/plugin/
      settings:               # optional; passed to the plugin's Factory
        url: https://nexus.local
```

- `file` is required. It must exist and be executable, or every command that launches the plugins fails, naming the plugin.
- viper lowercases map keys, so plugin names and setting keys reach the plugin in lower case (`authToken` arrives as `authtoken`).
- `--set plugins.<name>.settings.<key>=<value>` works; the environment cannot declare plugins or settings.
- `validate` and `vocabulary` launch every declared plugin: they start it and read its sentences, and send it no settings. `run` also configures each one, with its `settings`, once all have launched and before any scenario, so a plugin that refuses its settings fails the run at once.

**`types`:** the custom placeholder types, by name, which plugins' sentences use as `{<name>}` ([Custom placeholders](#custom-placeholders)). Each is a subset of JSON Schema for one simple type:

```yaml
apiVersion: sauron.delfimarime.github.io/v1alpha1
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

**`http`:** how Sauron reaches the network. TLS and proxy apply to every request the application makes through its one HTTP client; the rest is for the built-in file steps.

```yaml
apiVersion: sauron.delfimarime.github.io/v1alpha1
kind: Configuration
spec:
  http:
    tls:
      ca_file: /etc/ssl/corp-ca.pem
    proxy:
      url: http://proxy.example.com:3128
      username: sauron
      password: …               # prefer SAURON_HTTP_PROXY_PASSWORD
      no_proxy: [localhost, .internal]
    download:
      max_attempts: 3
      backoff: 2s
      max_size: 1GiB
      connect_timeout: 10s
      read_timeout: 30s
    servers:
      artifactory:
        url: https://artifacts.example.com/repo
        security:
          type: bearer
          token: …              # prefer SAURON_HTTP_SERVERS_ARTIFACTORY_SECURITY_TOKEN
```

- **Server names:** a server's name is one configuration key, so it holds only lower case letters, digits and `_`, starting with a letter: `nexus_local`, never `nexus.local` or `my-nexus`. Any other name fails the load, with the name to use instead.
- **TLS:** `ca_file` is a PEM bundle added to the system roots, never replacing them; it must be readable and hold a certificate, or the load fails. `insecure_skip_verify: true` turns verification off and logs a warning at startup.
- **Proxy:** with `proxy.url` unset, the environment (`HTTP_PROXY`, `HTTPS_PROXY`, `NO_PROXY`) applies. With it set, it replaces the environment completely, and `no_proxy` is the only exclusion list. The URL is absolute (`http`, `https` or `socks5`) and carries no credentials: they are `username` and `password`. `username`, `password` and `no_proxy` need a `url`.
- **Downloads** (the built-in file steps only):
  - `max_attempts` (at least 1) tries and `backoff` before the second, doubling after each. Retried: a transport error, a stalled connect or read, a 5xx or 429, a truncated body. Not retried: any other 4xx, 401 and 403 included, and a refused redirect.
  - `max_size` caps the bytes written; an artifact the service reports as larger is refused before it is fetched.
  - `connect_timeout` and `read_timeout` are stall timeouts of one attempt: the first bounds the connection, the second the idle time between two reads of the body. They are not a total deadline; the scenario's own timeout always wins. Sizes are written `512MiB`, `1GiB`.
- **Servers:** a named URL prefix and the credential its requests carry.
  - A request matches a server when the scheme and host are equal and the path prefix ends on a `/` boundary; the longest prefix wins. With no match the request carries no credential.
  - The `security.type` and the fields it requires: `basic` (`username`, `password`), `bearer` (`token`), `header` (`header`, `value`), `repository` (the repository's token sent as `Authorization: Bearer`; the repository must be GitLab or GitHub) and `netrc` (the login and password of the server's host, from `$NETRC` or else `~/.netrc`, read once when the run starts: a missing file or machine fails the start), and `maven` (`server`, the `<id>` of a `<server>` in `$MAVEN_SETTINGS` or else `~/.m2/settings.xml`, read once when the run starts, `${env.X}` expanded; a missing file or server, an unset variable or an encrypted `{…}` password fails the start, and the load requires `server`). The load checks the type, the repository and the `header` name; the secrets (`username`, `password`, `token`, `value`) are credentials, required only by `run` (`config.Credentials`), so `validate` and `vocabulary` need none.
  - A URL with `user:pass@` is refused, here and in a step. Errors name the server, never the secret.
  - The credential is set on the request, so a redirect to another domain drops it.
  - A server must be declared in the file before the environment can fill its secret: `SAURON_HTTP_SERVERS_<NAME>_SECURITY_TOKEN` overrides a `token` key that exists, it does not create the server.
- **Step headers:** `with the headers {table}` adds columns `header | value` to a download. `Authorization`, `Proxy-Authorization`, `Cookie` and any header the matched server's security sets are refused: credentials belong to `servers`.
- Plugins do not get this transport: each runs in its own process, with its own network and whatever its `settings` give it. Nothing under `http` or `archive` reaches a plugin or the template data's configuration.

**`archive`:** what an archive may expand to, checked on the bytes actually read, never on the sizes the archive declares. `max_extracted_size` (default 2GiB) and `max_entries` (default 100000). One sentence draws on one `max_extracted_size` budget across every pass it makes over the archive, a compressed stream's decompressed bytes included, whether a sentence reads them or not. The check pass, made once per archive and scenario, counts toward every sentence that reuses it; a tar's pax global headers count toward `max_entries` like any other entry. They alone bound an entry `is extracted as` a file. `max_saved_entry_size` (default 1MiB) bounds only an entry `is saved as` a value, which the State holds; over it the step fails naming the key. Text checks on files and entries (`should contain`, `should not contain`, `should match`, `should not match`) stream and have no size limit of their own: what they read of an entry is still bounded by `max_extracted_size`, and a positive check stops at the first find; `http.download.max_size` bounds downloads only. Decoder memory does not depend on these limits: a zstd frame declaring a window over 128MiB, or an xz stream a dictionary over 64MiB, is refused before its decoder allocates it, with an error naming that cap; every window the zstd and xz CLIs write by default, `xz -9` and `zstd -19` included, fits ([Architecture](#integration-internalintegration) has the bounds). An entry with `..`, an absolute path, a symbolic or hard link, a device or a named pipe is refused. The format is detected by the file's bytes, never its extension, but for brotli, which has no magic number: zip (and so jar, war, ear, apk and the rest of the zip family, also behind a prefix, as an executable jar or a self-extracting zip is), and tar (v7, ustar, pax and GNU; an all-zero first block is an empty tar), plain or compressed with gzip, zstd, xz, bzip2, lz4, snappy, MinLZ or brotli (tar.gz or tgz, tar.zst, tar.xz, tar.bz2, tar.br…). Brotli is recognised from its first bytes when they inflate to at least 1KiB; otherwise, as an incompressible content's do not, only a file named `*.br` is taken for brotli, once its first 64KiB inflate without a decoding error. A compressed file that holds no tar is one entry, named by the gzip header, else by the file's name without the compression's extension (`.gz`, `.zst`…). A file of none of them is refused with the formats tried (`not a supported archive (zip, tar, gz, zst, xz, bz2, lz4, sz, mz, br)`). A zip inside a compressed stream is not read.

**`registries`:** where the package and image sentences look. It holds no secret, so it is in the configuration's public view.

```yaml
apiVersion: sauron.delfimarime.github.io/v1alpha1
kind: Configuration
spec:
  registries:
    maven:     { server: nexus, pull_wait: 5m }
    npm:       { server: npm_internal, pull_wait: 1m }  # client: auto|npm|pnpm|yarn when no server
    container: { provider: docker, pull_wait: 2m, platform: linux/amd64 }
  http:
    servers:
      nexus:
        url: https://nexus.example.com/repository/maven-public
        security: { type: maven, server: nexus-releases }
```

- **`pull_wait`** (default `1m` for each registry; `0` checks once) is how long `should exist` and `is downloaded as` wait while the registry answers "not found" or fails in a way another attempt may not meet (a 5xx or 429, a connection that cannot be made or is reset); the scenario's timeout still wins. Any other error (a 401, say) fails at once.
- **`max_attempts`** (default 3, at least 1) and **`backoff`** (default `2s`) of `maven`, `npm` and `container` shape a registry's retries like `http.download`. The toolkit applies them (`builtin/toolkit_retry.go`); the container library's own retry is off.
- **`maven.server`** and **`npm.server`** name an `http.servers` entry, which must be declared; its URL is the repository and its credentials apply.
  - Maven with none is Maven Central, unless `settings.xml` has a `<mirror>` whose `mirrorOf` lists `*` or `central` (and not `!central`): that mirror replaces Central, and the credentials of its `<server>` apply.
  - npm with none reads the host's client configuration, chosen by **`npm.client`**: `auto` (default), `npm`, `pnpm` or `yarn`, anything else fails the load. Sauron never runs the client.
    - `npm` reads `~/.npmrc` (`NPM_CONFIG_USERCONFIG`; `NPM_CONFIG_REGISTRY` beats the file's `registry=`, never a scope's). `pnpm` reads that and then pnpm's global `rc` (`$XDG_CONFIG_HOME/pnpm/rc`, else `~/.config/pnpm/rc`; `~/Library/Preferences/pnpm/rc` on macOS). `yarn` reads `~/.yarnrc.yml` (`npmRegistryServer`, `npmScopes`, `npmRegistries`; `YARN_NPM_REGISTRY_SERVER`, `YARN_NPM_AUTH_TOKEN`), `~/.yarnrc` (`registry`; `YARN_REGISTRY`) and `.npmrc`. `auto` reads every file that exists, in the order `.npmrc`, pnpm `rc`, `.yarnrc.yml`, `.yarnrc`.
    - The registry is the `@scope:registry=` (Yarn: `npmScopes.<scope>.npmRegistryServer`), then `registry=`, else `registry.npmjs.org`. The credentials are the registry's `//host/path/:_authToken`, `_auth`, or `username` with `_password` (Yarn: `npmAuthToken`, `npmAuthIdent`), and `${ENV}` is expanded when the value is used (an unset variable is an error).
    - With several files, the first that sets a scope's registry, the default registry or a host's credential wins, each on its own. A debug log names the file that gave the registry (never the secret).
- **`container.provider`** is the CLI containers run with, `docker` (default) or `podman`; any other value fails the load. **`platform`** (default `linux/<host arch>`) is the os/arch whose image config the labels are read from.
- **Image credentials** are the host's: Docker's `config.json` and credential helpers, Podman's `auth.json`. `http.tls` and `http.proxy` apply; `http.servers` does not.
- **Maven passwords** that are encrypted (`{…}`) are refused with an error saying so; Maven profiles are not read.

**`execution.commands`:** the programs and containers a scenario runs.
- `environment` lists the host's variables a local run receives beside `PATH`, `HOME`, `TMPDIR`, `LANG` and `LC_ALL` (`JAVA_HOME` is how `jar` finds a JDK). A name must be an identifier, and one that starts with `SAURON_` (the binary's prefix) is refused at load; it is never passed, even listed.
- `max_output` (default `1MiB`) caps each output stream of a run; a run that writes more fails instead of being truncated.

### The language

Every sentence, with what it does, an example, its placeholders and their types, is listed by [`sauron vocabulary`](#the-vocabulary) for the configured repository, engine and plugins.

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
- A quoted value may hold any text, a quote inside written `"`; escapes apply only inside quotes. A bare value holds no whitespace, except inside a dynamic value, and no quote. A quoted list quotes each item (`"api", "web"`); a bare one does not (`api, web`).

**Typed values:** a value is checked before the method runs, and a value that is not valid fails the step naming its placeholder (`{status} "DONE": service: unknown status: "DONE"`, `{glob} "…": …`).
- `{glob}` (`using workflow`, `a new branch matching`) is a glob: `*` matches any run of characters, `/` included, and `?` one character; `[`, `]` and `\` are refused. `using workflow ""` selects every run.
- `{regexp}` must compile, `{url}` must be absolute, and `{status}` must be a known status.
- The tables (variables, artifacts, jobs) must have their header; a jobs table's start modes and statuses must be known.

**Dynamic values:** any value of a sentence, a table cell or a docstring may hold a Go template, filled when the step runs, before its value is converted.
- Every value may hold one, quoted or bare and whatever its type, whole or in the middle of the value: `the project "{{ .Parameters.project }}"`, `at most {{ .Parameters.limit }}`, `at most 2026.{{ .Values.n }}s`, `status should be {{ .Values.status }}`. A list's items are filled one by one when quoted, the whole list when bare.
- The template is filled before the value is converted. A bare value that held one must then still read as a value of its type, or the step fails, naming what it was filled as: `{duration} "2026.{{ .Values.n }}s": filled as "2026.xs": not a duration`, `{enum:AUTO,MANUAL} "{{ .Values.mode }}": filled as "LATER": not one of AUTO, MANUAL`.
- `validate` parses every template, so one that does not parse, or calls a function that is not allowed, is reported beforehand; what it fills is known only when the step runs.
- The namespaces:
  - `.Parameters` (the run's parameters);
  - `.Configuration`/`.Config`, the configuration's public view (`config.Configuration.Public()`): the repository's `kind` and `url`, each engine's `kind`, `url`, `namespace`, `refParameter` and `$ref`, and `execution`. It never holds a token or plugin settings;
  - `.Repository` and `.Engine` (`Kind`, `URL`; the engine's `Name`, and `Namespace` for Argo);
  - `.Git` (`Branch`, `Commit.SHA`/`ShortSHA`, `Event`, `At`), `.MergeRequest` (`ID`, `URL`) and `.Workflow` (`ID`, `URL`), once a step has produced them;
  - `.Values`/`.Execution.Values`, the scenario's shared values;
  - `.Files`, the absolute path of each of the scenario's files, by name, once a step or a plugin sets one.
- No logic: only fields and the functions `trunc`, `lower`, `upper`, `replace`, `trimPrefix`, `trimSuffix`, `regexQuote` and `printf`. A missing value fails the step, naming it; there is no default. A literal `{{` is written `{{"{{"}}`.

<a id="custom-placeholders"></a>**Custom placeholders:** a plugin's sentence may name a type the configuration defines (`spec.types`, see [Configuration](#configuration)), such as `the service is deployed to {environment}`; Sauron's own sentences use built-in placeholders only.
- A value is written as the built-in placeholder of its type: a `string` like `{string}`, quoted (`"{environment}"`) or bare as the sentence writes it; an `integer` like `{int}`, a `number` like `{float}`, a `boolean` like `{bool}`, always bare.
- A `string` type with an `enum` is always bare, one of its values (`deployed to staging`) or a dynamic value that fills to one. A word outside the enum leaves the step undefined, which `validate` does not report; a dynamic value filled to one fails the step (`filled as "qa": not an environment`). Integer, number and boolean enums are written like `{int}`/`{float}`/`{bool}` and fail the step with `not one of …`.
- The value is checked against the type once its dynamic values are filled, before the plugin is called; a value the type refuses fails the step naming the placeholder (`{replicas} "9": greater than 5`, `{environment} "Prod": does not match ^[a-z]+$`). `validate` reports a refused literal value beforehand.
- The plugin receives the base value: a string, an int64, a float64 or a bool.
- A plugin's sentence that names a type the configuration does not define fails every command that launches the plugins.

**Packages, images and runs:** the built-in ecosystem sentences, with no plugin. Every text placeholder is quoted; the ecosystem is the bare word `maven` or `npm`; an argument list is written in brackets, `["--dry-run", "--verbose"]`. Authentication is what the host already has ([`registries`](#configuration)); Sauron stores no new secret.
- **Packages:** `the {maven|npm} package "{string}" should exist`, `no {maven|npm} package "{string}" should exist` and `the {maven|npm} package "{string}" is downloaded as "{string}"`. The file it saves is an ordinary scenario file, so the `archive` and checksum sentences apply to it, and so do `file "{string}" should contain`, `should not contain`, `should match` and `should not match`.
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

**Git-only sentences:** `the workflow is started on the merge request`, `a workflow should be triggered` and `no workflow should be triggered` need the repository's own CI as the engine (`$ref: repository`). With another engine they fail with `integration.ErrNotGitEngine` when they run. `sauron validate` reports each of them beforehand (`validate: line N: scenario "…": "…": integration: …`) when the engine is not the repository's own CI: the default engine (`default: true`), or the one `--engine` names, as in `run`; an unknown name is an error. With no default and no `--engine`, the repository's own CI runs and there is nothing to report.

**What each provider does not support** (the specification's Service support tab):
- GitHub: no stage, no job artifacts, no start on a pull request, approvals without variables.
- GitLab: no workflow artifacts.
- Argo: no stage, no `CANCELED`; a start on the branch needs a named branch, as Argo has no default branch.

### The vocabulary

`sauron vocabulary [file]` (alias `vocab`) shows what scenarios can be written with the configuration: the sentences, every placeholder type and the dynamic values.

- **What it holds:**
  - the sentences usable with the configured repository and engine: the Git-only sentences are left out when the engine is not the repository's own CI, and every enabled plugin's sentences are added;
  - every built-in placeholder type, used or not, and the configuration's custom types;
  - every field a dynamic value may read.
- **The engine:** it needs one, from `--engine` or the configuration's `default: true`; with none it fails with `vocabulary: the vocabulary depends on the engine; set --engine`. `--repository-kind` overrides the repository's kind.
- **Credentials:** it calls no Git host or engine, needs none, and has no `--repository-url` or `--repository-token`: a repository in the configuration with no token loads all the same.
- **Plugins:** it launches them and reads their sentences, as `validate` does, and sends them no settings.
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
apiVersion: sauron.delfimarime.github.io/v1alpha1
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
  - `block.kind` is `table` or `docstring`. Sauron's tables list their columns; a plugin's table lists none.

### Telemetry

**Logs**
- ECS JSON on stderr; stdout is the command's output.
- Tagged with `service.name` and `service.version`.
- `run` also writes the same lines, at `log.level` and with the configuration's secrets masked, to the report's `logs.jsonl` files (see [Report directory](#report-directory)): a line with a `trace.id` to its scenario's, any other to the run's.
- What the console shows is masked on stderr as the report's files are: its log lines and its spans carry the configuration's secrets as `***`, and its spans are OTLP JSON Lines, as in `traces.jsonl`.
- At debug, every HTTP request logs a line: `http.request.method`, `url.full` (without credentials or query), `http.response.status_code`, `event.duration`, and the trace.
- A plugin's log lines, which its operations write with `extension.Logger(ctx)` (see the SDK's [Packages](../plugin-sdk/README.md#packages)), are written with Sauron's own: at `log.level`, masked, and, in `run`, in the `logs.jsonl` of the scenario whose `trace.id` they carry. A line with no trace id (a panic, the plugin's start-up) goes to the run's. Once the plugin serves, go-plugin replaces its `os.Stderr` with a stream Sauron discards: only `extension.Logger`, which keeps the stderr of the plugin's start-up, still reaches Sauron, and any other write to `os.Stderr` is lost.

**Traces** are OpenTelemetry, and only `run` records them: `validate` and `vocabulary` record none and read no `OTEL_*`. `run` writes every span to the report's `traces.jsonl` files (see [Report directory](#report-directory)), and also exports it when `OTEL_TRACES_EXPORTER` names an exporter:
- `otlp`: over `OTEL_EXPORTER_OTLP_[TRACES_]PROTOCOL`, `grpc` or `http/protobuf` (the default). The exporters read the other `OTEL_EXPORTER_OTLP_*` themselves. What it sends is masked as the files are: the configuration's secrets as `***`, `url.full` without its query.
- `console`: OTLP JSON Lines on stderr, one span per line, masked as the files are, written as log lines are, so above the live table.

**Spans:** `run` is one root span named by its path (`sauron run`). Nested under it:
- `discover`;
- `parse`, per file;
- every HTTP request;
- every gRPC call to a plugin.

`sauron run` also records one trace per scenario, linked to the command's span, so a scenario's spans, its plugins' and its cleanup's among them, share a trace id that `ScenarioStarted` carries. Under the scenario's span (`scenario <name>`) each step has a span (`step <text>`), never nested in the previous step's; the HTTP requests and gRPC calls of a step and of the cleanup nest under them. The scenario's span ends after its cleanup. A scenario that never started has none.

Plugins receive none of Sauron's environment, `OTEL_*` included. They continue the trace from each call's `traceparent` and send their spans back to Sauron, which exports them with its own (see [Plugins](#plugins-internalintegrationplugin)).

## Architecture

All paths below are under `cli/`.

### Entry point and wiring

- **`cmd/main.go`** holds `AppName`, `AppVersion` and `AppHash` (defaults `sauron`, `dev`, `none`), set with `-ldflags`. `AppName` also sets the environment prefix.
  - It builds the root context and turns SIGINT and SIGTERM into it with `escalatingSignals` (`signals.go`): the first SIGINT closes the drain channel it returns, the second SIGINT or any SIGTERM cancels the context, and the default handling is then restored, so a third SIGINT kills. It runs the root command with `ExecuteContext` on that context and hands the drain to it with `cmd.WithDrain`.
- **`internal/app`** is the application's core: what every invocation shares, whatever runs on it.
  - **The base graph** (`app.newFxOptions`): the `config.BuildInfo`, the loaded `config.Configuration` (supplied, never loaded by the graph), telemetry, the `*http.Client` and the worker pool. The pool (`newPool`, a `pond.Pool` from `github.com/alitto/pond/v2`) runs at most `execution.concurrency` tasks at once (`GOMAXPROCS` when it is 0 or below), lowered to the selected engine's `concurrency` when that is set, and stops with the application once its running tasks finish; whatever runs in parallel runs on it. The client starts plain, with no timeout of its own (the request's ctx bounds it), and every member of the graph's `http.client` group, a `func(*http.Client)`, configures it.
  - **The lifecycle:** `app.Execute[T](ctx, build, cfg, fn, opts...)` takes the build, the loaded configuration `cfg` (supplied with `fx.Supply`), a function and extra `fx.Option`s. It creates the fx application of the base graph and those options, starts it, calls the function with the use case `T`, and stops it, even on failure, on a ctx cut from the command's cancellation. A constructor that fails is reported by its own error (`dig.RootCause`).
  - **The root span:** the root command's `PersistentPreRun` records the command path (`app.WithCommand`), and `Execute` opens the root span with it, on the graph's `trace.Tracer` (a no-op when the graph has none), and ends it with `telemetry.End(span, err)`.
- **`internal/app/config`** loads `Configuration`. A command calls it before the graph exists (see `internal/cmd`), so nothing in a graph loads it.
  - Its sources are `config.Option`s: `WithFile`, `WithOverrides`, `WithEngine`, `WithParameters`; `config.Load(prefix, opts...)` reads them, and with none only the defaults and the environment are read.
  - `load.go`: `Load` checks the structure only. the file is read by a viper of its own (`readSpec`), which checks the header (`apiVersion`, `configurationKind`) and the top-level keys, then `checkSpec` (`load_strict.go`) decodes its `spec` into a throwaway `Configuration` with no weak typing (hooks `durationText` and `wholeNumbers`) and refuses keys with no value (`checkValues`, plugin settings aside) and types with no definition. `mergeFile` merges that `spec` into the main viper, under the same keys as the defaults, the environment and `--set`. The final `Unmarshal` stays weak, so it is the path that parses environment and `--set` text.
  - `Configuration.validate` checks the structure on load, `validateTypes` included; it never checks a credential.
  - `load_host.go`: `Load` fills `Configuration.Host`, which no key sets: the absolute paths of the host's tool files (the netrc file, Maven's `settings.xml`, `.npmrc`, pnpm's `rc`, `.yarnrc`, `.yarnrc.yml`), each from its variable when set (`NETRC`, `MAVEN_SETTINGS`, `NPM_CONFIG_USERCONFIG`, `XDG_CONFIG_HOME`), else under the home directory, with `~` expanded and a relative path made absolute. Without a home directory, the files under it are empty paths, which a tool reads as missing files; only a `~` path then fails the load.
  - `requirement.go`: a `config.Requirement` is a `func(Configuration) error` for what a command needs beyond the structure. `Configuration.Require(needs...)` runs every one and joins all the failures as `config: invalid: <failures>`. `config.Credentials` is the one requirement: the repository's token, when a repository is set (its message is the one under [Configuration](#configuration)), and each HTTP server's secrets (`http.servers "<name>": security <type> needs <fields>`); an engine's token is optional.
  - `custom_type.go`: `Type` is a custom type (`Configuration.Types`, `spec.types`), the JSON Schema subset with its unknown keywords kept in a `,remain` field; `validate` checks it (names through `expression.CheckCustomName`), and `Type.Checker()` returns the check of one value (type, enum, length, pattern, bounds), the pattern compiled once. Numbers are compared as exact `*big.Float`s.
  - `Configuration` is everything about where and how a scenario runs: a test never carries addresses, credentials, timeouts or cleanup.
  - The TLS CA file is read in one place, `config.TLS.AppendCA(pool)`, with the base pool passed in (the system pool in `app`, an empty pool in config validation).
  - `Configuration.Engine()` returns the selected engine (`EngineName`).
  - `Configuration.Public()` is the credential-free view, tested to hold no token; it is the only view of the configuration templates see.
- **What a command adds:** its use case's options (`usecase.New<Name>FxOptions`, which bring the service layer the use case needs), passed as extra options to `app.Execute`; the configuration is the command's own, loaded before. fx builds everything else, and only what the use case needs.
- **`internal/app/telemetry`**:
  - provides the `*zap.Logger` (ECS encoder, `go.elastic.co/ecszap`), which is also fx's event logger, logging fx events at debug;
  - provides the OpenTelemetry `trace.TracerProvider`, a no-op unless the command adds `telemetry.WithTracing()` (only `usecase.NewRunFxOptions` does). `WithTracing` provides the `*telemetry.TraceFileRouter` and replaces the tracer with a recording one (`newRecordingTracer`), built with the graph: its processors are created when the application starts, with the start's ctx, and flushed when it stops, after which the router closes its files. A simple processor exports each span as it ends through `secretMaskingTraceClient` (drops `url.full`'s query, masks `config.SecretMask`'s secrets in the status, attributes and events) to `spanFileClient`, which writes it as one OTLP JSON line through the router; when `OTEL_TRACES_EXPORTER` names one, a batch processor feeds the exporter through its own `secretMaskingTraceClient`: OTLP's client, or `spanConsoleClient`, which writes each span to stderr as one OTLP JSON line, encoded as `spanFileClient`'s (`tracing_otlp_json_lines.go`). It is injected, never installed as OpenTelemetry's global;
  - `TraceFileRouter` (`trace_file_router.go`) maps a trace id to the `traces.jsonl` and `logs.jsonl` of a folder: `Open(traceID, dir)` makes the folder and the files, `Close(traceID)` closes them. A span or a log line of no open trace goes to the run's files, which `Open("", root)` opens; spans that end before it opens are held, then written to it first, log lines are dropped. A failed write goes neither to the span processor nor to the logger, which would print it on stderr: the router keeps the first and the next `Open` or `Close`, or its closing on stop, returns it, so it fails the run. `traceFileLogCore` (`logging_trace_file_core.go`) is the logger's second core, teed beside stderr's by `newLogger` when the graph has a router (only `run`'s): it encodes ECS, masks the secrets in each string of the line as it reads unescaped (`maskJSONStrings`, which `secretMaskingWriteSyncer` also applies to stderr's lines), and writes the line by its `trace.id`;
  - provides the graph's one `trace.Tracer` (`newSpanTracer`), named after the build. Whatever records spans takes it; only what instruments a transport (the HTTP client, the plugins' gRPC) takes the provider;
  - provides the `telemetry.Relay` of the plugins' spans, which ends each on every processor through a `broadcastingSpanProcessor`, so they reach the files and the exporter (nil with traces off);
  - joins the `http.client` group with a `func(*http.Client)` that wraps the client's transport (`HTTPTransport`): each request records a span and is logged, inside that span;
  - offers `GRPCClientHandler` for the calls to plugins, `End(span, err)`, and `WithTrace(ctx, logger)`, which adds `trace.id`/`span.id` to a log line.

### Commands and use cases

- **`internal/cmd`:** each command is a handler (`run`, `validate`, `vocabulary`) that receives the build and the loaded configuration and calls `app.Execute` with a sub-function (`runWith`, `validateWith`, `vocabularyWith`) and its use case; `run` and `validate` add the engine. The sub-function prints the use case's result. `run` takes exactly two arguments, the path and the report directory (`RunRequest.ReportDir`), which `runWith` names last (`Report: <dir>`); it also passes the plan a `progressTableMonitor` (`cmd_run_progress_table.go`, with the `progressTable` it folds the events into, one row per scenario in the order written): it draws the table with a `progressTableRenderer`, the `liveTableRenderer` on a terminal or the `appendingTableRenderer`; the live one also takes the logger's writer, through an `fx.Decorate` of `run`'s graph, so a log line prints above the table; both renderers and the final table share a `tableFormatter` (the column widths, the cells and the error block), all three in `cmd_run_progress_table_rendering.go`. The final table is built from the result alone (`tableOfResult`): its planned scenarios, which give each row its group and its steps' keywords, and their results.
  - **`cmd_root.go`:** `New(name, version, hash, opts...)` takes `Option`s. `WithDrain(drain)` puts the drain channel in every `RunRequest` (none without it, so the run never drains), and the root's `PersistentPreRun` gives every command a ctx that the drain cancels when it closes while no run's use case runs (`drainSignal`): `run` marks the time its use case runs, inside `app.Execute`, so the application's start and stop are outside it.
  - **`flags_config.go`:** one `configFlags` bundle holds every flag that shapes the configuration, and each command binds only the ones it uses: `bindSource` (`--config`, `--set`), `bindEngine` (`--engine`), `bindRepositoryKind` (`--repository-kind`) and `bindTarget` (`--repository-{kind,url,token}`, `--engine`, `--parameter`; `run` only). `options()` turns them into `config.Option`s, the repository flags after `--set` so they win over it.
  - **`loadConfig(build, flags, needs...)`** is the one way a command loads the configuration: `config.Load`, then `Configuration.Require(needs...)`. A failure is the command's error, returned before any graph exists, so it prints one line and no fx event log. `run` passes `config.Credentials`; `validate` and `vocabulary` pass none; `version` loads nothing.
  - **`cmd_vocabulary.go`** (`NewVocabularyCmd`): the graph is the base graph plus `usecase.NewVocabularyFxOptions()` (the catalog, the plugins' launch and the use case; no engine, no godog). `vocabularyWith(ctx, out, uc, o)` encodes the document (JSON indented, HTML escaping off; YAML with `go.yaml.in/yaml/v3`, indented by two) and writes it to the file (a missing folder is not made), to the output, or, for a page with no file, to `serve`: a `net/http` server on `--addr` that shuts down on the command's cancellation, on a `context.WithoutCancel` with a 5s timeout.
  - **`web`** renders the page: `web.Render(w, doc)` embeds `index.html.tmpl`, `app.js` and `app.css` (`//go:embed`) and fills the template with the CSS and script inline and the document as JSON in `<script id="vocabulary" type="application/json">`. `<`, `>`, `&` and `/` are escaped in it, so the page holds no literal URL or `</script`. Go writes only the header's chips (version, repository, engine); the browser draws everything else from the embedded document, including the JSON and YAML downloads (the page's own YAML writer, not the CLI's). Its errors start with `web:`. A test checks the page holds no external reference (`http(s)://`, `<link`, `src=`, `@import`, `url(`).
- **`internal/usecase`:** `usecase.UseCase[R, O]` is the one contract; the package is flat, with files by subject: `use_case.go` holds the contract, `fx.go` every `New<Name>FxOptions`, `<name>_use_case.go` (`run_use_case.go`, `validate_use_case.go`, `vocabulary_use_case.go`) each use case's `<Name>Request`/`<Name>Result`, its implementation and its `New<Name>UseCase`, and `vocabulary_document.go` the vocabulary document's types.
  - The run use case hands its request to the `ExecutionService`, with the request's `Monitor` (`run` passes its progress table), and returns what ran together with the run's error. `NewRunFxOptions` adds `telemetry.WithTracing()`, so only `run` traces, `integration.NewFxOptions()`, whose `service.ScenarioInitializer` the suite runner binds every scenario's steps with, and `plugin.NewFxOptions()` with `plugin.WithConfigure()`, so the application launches and configures the declared plugins at start. Building the providers needs a repository, so `run` fails without one.
  - The validate use case parses with the same `service.FeatureParser` and `service.DiscoveryService` as the `ExecutionService`, and takes the `integration.Catalog` (`NewValidateFxOptions` is `discovery.NewFxOptions()`, `integration.NewFxOptions()` and `plugin.NewFxOptions()`, so the plugins launch with the application, without `plugin.WithConfigure()`). A feature that comes back with a group error is still checked, and its report joins both. `checkSteps` passes every step to `Catalog.Check`: the one place that reports a sentence the engine cannot carry out (a Git-only one on another engine) and a literal value its type refuses, for every type. A step no definition matches is not reported. `validateWith` indents each further line of a feature's error under it.
  - **The vocabulary use case** (`vocabulary_use_case.go`) builds the [vocabulary document](#the-vocabulary-document): it holds `VocabularyRequest` (empty) and `VocabularyResult = Vocabulary`, and `vocabulary_document.go` the document's types (each prefixed `Vocabulary`) with their json and yaml tags; the use case returns `ErrVocabularyNoEngine` when `Configuration.Engine()` finds none, takes the sentences from `Catalog.Definitions()` (those not `Unsupported`), the types from `runtime.Types.All()`, the dynamic values from `runtime.DynamicValues()`, and sorts the sentences; `vocabularyTypesOf` only maps each `runtime.ParameterType` to the document's `VocabularyType`. `NewVocabularyFxOptions` is `integration.NewFxOptions()`, `plugin.NewFxOptions()` and the use case.
    - Its tests validate the output against the JSON Schema (with `github.com/santhosh-tekuri/jsonschema/v6`, a test-only dependency), and keep the golden `testdata/vocabulary.yaml`, regenerated with `go test ./internal/usecase -run TestVocabularyUseCaseExecuteMatchesTheSample -update`; the page's tests render that sample.
  - The validate and vocabulary use cases are the only importers of the integration root outside `internal/integration`.

### Service layer (`internal/service`)

The service layer the use cases call. It is not `integration/service`, the contracts of the outside systems. `internal/service` holds the contracts only, a file per subject: `ports.go` the interfaces (`ExecutionService`, `DiscoveryService`, `FeatureParser`), the initializer port (`ScenarioInitializer`, `func(dir FeatureDir, report FactsReporter, sc *godog.ScenarioContext)`, where `FeatureDir` is `func(uri string) (string, error)`, the folder of a scenario's feature file, and `FactsReporter` is `func(p *godog.Scenario, facts ScenarioFacts)`, told a scenario's engine facts, everything known so far, while or after a step changed them, and returning nothing so a report never fails a scenario; both supplied by whoever runs the suite) and `ErrNotImplemented`; `execution_plan.go` the plan (`ExecutionPlan`, with its `ReportDir`, an optional `Monitor` and an optional `Drain` channel, and `PlannedScenario`: group and steps' keywords, and `StepText`, a step with its keyword); `execution_result.go` the result (`ExecutionResult`, flat, with the planned scenarios and the finished scenarios' results in the order written, `ScenarioResult` with its `OutcomeReason`, the step it stopped at, how that step ended (`StepStatus`) and its duration, and `SetupFailed` and `CleanupFailed`, the one Setup and Cleanup rule that the table and the report read, `Outcome`, `OutcomeReason` and `StepStatus`, strings whose values are the report's words (an empty reason is none)); `feature.go` the discovered model (`Scenario`, whose `Location`, `"path:line"`, finds the same scenario in the plan, a suite, the report and the table, because godog parses the files again with other ids, `Source`, `Feature`, `GroupTagPrefix`); `events.go` the events (`RunStarted`, `ScenarioWaiting`, `ScenarioStarted`, `StepStarted`, `StepFinished`, `ScenarioFactsChanged`, `ScenarioFinished`, `RunDraining`, `RunFinished`), the engine facts they carry (`ScenarioFacts`: branch, commit, merge request, the last Git event and its time, and every `WorkflowRun` in order) and `Monitor`, which a run notifies of them, with `MonitorFunc` adapting a function; `mock/` their mocks. Two children implement them, each with its `NewFxOptions`, and meet only through the contracts: `service/discovery` (the `DiscoveryService` and the `FeatureParser`) and `service/execution` (the `ExecutionService`, which takes parsing and discovery as injected contracts). The commands include them beside the use case's options (`run` both, `validate` discovery), so `usecase` imports the contracts only. Errors start with the part that failed: `discovery:`, `parser:`, `group:`, `execution:`, `executor:`.

- **Tracing:** the parser, the `DiscoveryService` and the `ExecutionService` (for its suite runner) take the graph's `trace.Tracer` (from `internal/app/telemetry`), never the provider.
- **`service/discovery`**:
  - **The `DiscoveryService`** (`discovery.go`, `newDiscoveryService(tracer)`) resolves one path into its feature files, one `Source` each: the file itself (`*.feature` only), or the `.feature` files directly inside a book, sorted (subdirectories are not read). The `ExecutionService` uses it, and so does the validate use case.
  - **The `FeatureParser`** (`parser.go`, `featureParser`, `newFeatureParser(tracer)`) parses a `.feature` file with `cucumber/gherkin` and records each scenario's group and each step's keyword as written, `And` and `But` included, on the `Feature` (`Feature.GroupOf`, `Feature.KeywordOf`): `@sauron_group_<name>`, read from the pickle's tags, which hold the ones cascaded from the feature, rule and examples (`groupOf`). A scenario in two groups is a `group:` error naming the file, the line and both groups, and so is a group name with a `,`, a `~` or a `&&`; `Parse` returns them joined, together with the feature, so the validate use case still checks its steps. A read or syntax error comes back without a feature.
  - A `Feature` is a file's contents, its pickles, their groups and their steps' keywords. A `Scenario` is a `*messages.Pickle` plus its `Source` (path, and book when it has one).
- **`service/execution`**: the `ExecutionService` (`service.go`, `executionService`) runs an `ExecutionPlan` (one `Path`). The service is a factory: it builds the godog suite runner itself, so `execution.NewFxOptions()` provides only the `ExecutionService`, and makes one `run` per `Run` (`run.go`), never reused, which owns that run's folder, permits, pool of suites, monitor and report, so two runs share no state. A run's admission is a child of the run's ctx, so it ends with it: one watcher goroutine per run ends it sooner, with `errDrained` as its cause, when the plan's `Drain` is closed, and sends `RunDraining` once (a nil `Drain` never drains). The admission check and the suites' admission take the admission; the steps and the cleanup keep the run's ctx, so a drain lets the running scenarios finish and a cancel after it still interrupts their step. It discovers the feature files, parses every one before anything runs (a file that cannot be read fails the run before a group error does) and plans the suites (`suite.go`, `planSuites`, from `Feature.GroupOf`): one suite for the scenarios in no group, and one per group, each feature file with only the suite's scenarios. The run admits the suites one after another, in the plan's order, and runs each admitted suite as a task of a `pond.Pool` of their number made for the run, so a suite waits only for its permits, never for a worker. That pool is not stopped: its workers exit once its queue is empty. A suite never admitted, because the run was drained or cancelled first, is finished by the run without calling the suite runner. The plan is computed once per run, and the result collector, the report and the scenarios' folders share it. The `ExecutionResult` holds the planned scenarios and the finished scenarios' results, in the order written (`ExecutionResult.Passed` decides the exit code). A run that fails after scenarios ran (a suite's error) returns what ran together with the error; one that fails before (discovery, parsing, a report directory that is not empty, the run's folder) returns no result.
  - **Suite admission** (`suite_admission.go`): the permits admit whole suites, never a scenario. `run.suites` builds the ungrouped suite at a godog concurrency of max(N - G, 1) and each group at 1, fixed for the run, and a suite holds as many permits as its concurrency. The permits are a `semaphore.Weighted` of `Configuration.Concurrency()`, made per run. `run.runSuites` asks for each suite's permits in the order `run.suites` returns them, the groups first by name, then the ungrouped suite, all at once, within the admission, and gives them back when the suite runner returns, whatever it returns, a panic included; a suite's error does not stop the suites behind it, and the run's error is the first admitted suite's. When a suite's permits are not free, the run sends `ScenarioWaiting` once for each scenario of it and of the suites behind it. When the admission ends before a suite has its permits, the run sends `ScenarioFinished`, skipped as drained or cancelled, for each scenario of it and of the suites behind it, without calling the suite runner: no hook runs and no folder is made. A suite's wait is outside its scenarios' timeouts and durations. Inside an admitted suite, the admission check skips the scenarios that had not started.
  - **The folders**: each `run` makes its folder (`os.MkdirTemp("", "sauron-*")`) and removes it when it ends. The suite runner makes a folder in it per feature file of a suite (`<feature>-*`, a random suffix, so every suite and every attempt has folders of its own), the first time one of its scenarios asks, and removes them when the suite ends; the integration's initializer makes each scenario's folder in its feature file's. They are real folders, because plugins read and write them by path. A folder that cannot be made errors its scenario; one that cannot be removed fails the suite or the run.
  - **The report** (`report.go`, `report_directories.go`): `reportDirectoryWriter` is one of the run's monitors, made by `newRun` when the plan has a `ReportDir` (the command always gives one; an empty one writes no report), so it sees the events behind `withSecretMaskingDecorator`. `newReportDirectoryWriter` refuses a folder that is not empty and makes an absent one, before `RunStarted`. Its `Notify` folds each event into `scenarioRecords` (each a `PlannedScenario` and what its events said), then rewrites whole the files the event changed: the run's `overview.yaml`, and each changed scenario's `overview.yaml` and `bdd.txt` (a `ScenarioFactsChanged` replaces the scenario's facts and rewrites only its `overview.yaml`; no other monitor has a case for it), in the folder `scenarioDirectories` gives it, fixed in the order written before any scenario runs. It finds a scenario by its `Location`, and a step by its index. A write error never reaches a scenario: the writer keeps the first, joins it to `RunFinished`'s error so the run's `overview.yaml` fails the run, `run.close` returns it, and `Run` returns the result with it. From `Notify` it also has its `scenarioTelemetryFileOpener` open the telemetry files through the `telemetryFileRouter` (the graph's `*telemetry.TraceFileRouter`, which `newExecutionService` takes and `newRun` hands the writer): the run's at the report's root on `RunStarted`, which telemetry closes when it stops, and a scenario's in its folder from its `ScenarioStarted`, by its trace id, to its `ScenarioFinished`. A scenario without a trace id gets none, and one whose files did not open closes none. An open or close error is kept as a write's is.
  - **The suite** (`suite.go`): the suite runner's contract, `suiteRunner`, and what it runs, `suite`: its feature files, each with only the suite's pickles, the tag filter that makes godog keep the same ones, its concurrency (the permits it holds), the run's admission, and the run's folder and monitor. A suite runner returns only the suite's error: it tells the monitor of every scenario it reached.
  - **The suite runner** (`suite_runner.go`, `godogSuiteRunner`, `newSuiteRunner(logger, tracer, initializer)`) runs a suite on `cucumber/godog`: `godogSuiteInput` is what godog reads of it (the feature files' contents) and what it leaves to the suite runner (the scenarios without steps, which godog fails before any hook runs, and the count of the others, checked once godog returns). Its `ScenarioInitializer` is the injected `service.ScenarioInitializer`, which binds the scenario's steps, wrapped by the run's decorators; the suite runner adapts it to godog once per suite, with the `FeatureDir` that gives a scenario's feature file's folder from its `Uri`, and the event tracker's `reportFacts` as the `FactsReporter`.
  - **The decorators** (`decorators.go`): a `scenarioDecoratorFunc` is `func(next service.ScenarioInitializer) service.ScenarioInitializer`. It registers its Before hooks, calls `next` with the suite's `FeatureDir` and `FactsReporter`, unchanged, then registers its After hooks; godog runs hooks in the order registered and calls the initializer once per scenario, so a decorator's hooks surround `next`'s and its closure holds the scenario's state. `decorateInitializer` applies them, the first outermost: `withFinishedEventDecorator` (the event tracker's, below), `withAdmissionCheckDecorator` (when the run admits no further scenario, cancelled or drained, before the scenario starts, it does not call `next`: the scenario is `OutcomeSkipped`, with no step bound), `withScenarioSpansDecorator` (starts the scenario's trace and each step's span on the graph's `trace.Tracer`, in the ctx; its After hook is registered after `next`'s, so the span ends after the cleanup), `withStartAndStepEventsDecorator`, `withScenarioTimeoutDecorator` (bounds the scenario by the suite's timeout; its After hook is registered before `next`'s, so the deadline is lifted and the ctx cut from the run's cancellation before the integration's cleanup runs, and it marks that ctx when its own deadline, not the run's, ran out).
  - **The events** (`event_tracker.go`): one `scenarioEventTracker` per suite turns godog's hooks into events through its two decorators, which share each scenario's progress (the run itself sends `ScenarioWaiting`, see Suite admission). `withStartAndStepEventsDecorator` sends `ScenarioStarted`, with its trace id, when the scenario starts, then `StepStarted` and `StepFinished` for every step, those godog skips after a failure included (when a Before hook failed, godog hands its error to the first step, which never runs: the tracker reports that step skipped, and the scenario stopped at no step); `reportFacts` sends `ScenarioFactsChanged` for the scenario the integration reports, by its `Location`, between the step's `StepStarted` and `StepFinished`, as the integration's step hooks run inside the tracker's; `withFinishedEventDecorator` sends `ScenarioFinished` after the cleanup, for a skipped scenario too, and after the hooks of the last step (godog runs the After hooks with the failing step, before the skipped ones). `classifyOutcome` gives the outcome and reason from the error godog accumulated (an undefined step, a pending one or a setup error errors the scenario; a cancelled run skips it, and a drained one skips it as drained; its own timeout fails it as timed out; anything else fails it), and `trackStepless` finishes a scenario without steps. The count of `ScenarioFinished` is the suite runner's check that godog ran every scenario.
  - **The monitor** (`monitors.go`): each `run` notifies one `monitor`, `decorateMonitor(broadcastMonitor(results, plan.Monitor, report), withSerializedDeliveryDecorator, withSecretMaskingDecorator(mask))`. `broadcastMonitor` notifies each monitor in turn and skips a nil one; `withSerializedDeliveryDecorator` delivers one event at a time, in one global order, so a monitor needs no lock; `withSecretMaskingDecorator` masks the configuration's secrets (`config.SecretMask`) in the events' errors, which still wrap the original. `scenarioResultCollector` builds the `ExecutionResult` from the `ScenarioFinished` events, with the planned scenarios. `start` sends `RunStarted`, with every planned scenario, its group and its steps' keywords (`plannedOf`), before the suites, and `RunFinished`, with the run's error, after them.
    - A group's suite runs godog at concurrency 1, inside its pool task, so its scenarios run in the order written; the suite of the scenarios in no group runs it at max(N - G, 1), on godog's own goroutines. The suite runner knows nothing of books. Several suites run at once in one process; `TestExecutionServiceRunsGodogInParallel`, run with `-race`, guards that godog shares no state between them.
    - A step no sentence matches errors its scenario with `ErrNotImplemented`, naming the step.
  - Its tests parse real feature files with `service/discovery`'s service and parser, which `realDiscovery` (`util_test.go`) builds from `discovery.NewFxOptions()`.

### Contracts (`internal/integration/service`)

One file per role. A contract method sets no timeout of its own: Sauron hands it the scenario's ctx as it is, and a waiting method keeps checking until ctx is done. Every method receives typed values (see the binder below):

- **`Repository`** (`repository.go`) is the one Git host:
  - the project and the branch in context (created lazily): `Branch`, `NewBranch`, `NewBranchMatching(ctx, step.Glob, base)`;
  - the merge request and staged changes: `FileIsStagedWith`, and `VersionIsStaged(ctx, eco, path, version)` for every version-staging sentence (`Ecosystem` is `npm`, `maven`, `go` or `go toolchain`; an empty path is the root manifest);
  - the Git events: `CommitIsPushed`, `MergeRequestIsOpenedInto`.
- **`Engine`** (`engine.go`) runs workflows: `UsingWorkflow(ctx, step.Glob)`, the starts on a branch or a commit and `UserTriggersJob` (each taking `[]service.Variable`, nil without a table), and every expectation (`service.Status`, `[]string` artifacts, `[]service.JobRow`, `*regexp.Regexp`), with the negated ones `NoJobShouldExist`, `JobLogShouldNotContain` and `JobLogShouldNotMatch`.
- **`GitEngine`** embeds `Engine` for the repository's own CI. It adds `WorkflowIsStartedOnMergeRequest`, `WorkflowShouldBeTriggered` and `NoWorkflowShouldBeTriggered`. Argo Workflows is a plain `Engine`.
- **The roles** (`state.go`) are the parts of the scenario's State each provider sees:
  - `RepositoryState` (`WithGitRef`): the repository records a `step.GitRef` (branch, commit, `MergeRequest{ID, URL}`, last Git event and its time);
  - `EngineState` (`GitRef`, `WithWorkflow`, `Folder`): the engine reads the GitRef, records the `step.Workflow{ID, URL}` and reaches the scenario's folder (`service.Folder`), where it writes the job logs it reads;
  - `CIState` is both, for the repository's own CI.
- **`status.go`** is the status model: `Status` (its `UnmarshalText` is `ParseStatus`, so a `{status}` converts with no decoder), `ParseStatus`, `Reached(got, want)`, `Finished(st)`, `StartMode`. `Statuses` and `StartModes` list every value, and `ParseStatus`/`parseStartMode` check against them, so each list is the one source.
- **`tables.go`** holds the table schemas: `Variable`, `JobRow`, their columns (`VariablesTable`, `ArtifactsTable`, `JobsTable`), and `ReadVariables`/`ReadArtifacts`/`ReadJobRows`. They fail with `step.ErrTable` on a missing table or header. The binder uses them as decoders; providers never read a table.
- **The toolkit's contracts** are split by what they work on: `toolkit_files.go` (`Downloader`, `Checksum`, `Archive`, `Artifacts`, `Files`, with `FileRef`, `Algorithm` and `Header`), `toolkit_registries.go` (`Packages`, `Images`, with `Resolved`, `Label` and `PackageEcosystem`) and `toolkit_commands.go` (`Commands`, `Containers`, with `Command` and `RunResult`). The ecosystem contracts are `Packages`, `Files`, `Images`, `Commands` and `Containers`, shaped by behaviour (`PackageIsDownloaded(ctx, eco, coordinate, alias)`, `ContainerRuns(ctx, alias, args)`). `PackageEcosystem` (`maven`, `npm`; `UnmarshalText`, the `PackageEcosystems` list) follows `Algorithm` (`Algorithm.New()` is the one hash table), `Ecosystem` (`npm`, `maven`, `go`, `go toolchain`) is only the `VersionIsStaged` argument. `Label` and its table decoder follow `Header`. `Resolved{URL, Name, Authorization, Verify}` is what a package registry resolves a coordinate to; `Command` and `RunResult{ExitCode, Stdout, Stderr}` are what a run takes and gives.
- **`mock/`** (`servicemock`) holds one `MockBased<Interface>` per contract; the list is in the [constitution](CONSTITUTION.md#tests).

### Service building blocks (`internal/integration/service/lifecycle`, `service/expect`)

The rules every built-in provider shares, so a provider implements only the calls to its service. `lifecycle` is one package; its names carry what they are, so none repeats the package (`lifecycle.Undo`, `lifecycle.Runs`). A service implements only `RunRecorder`, `RunFinder` and `WorktreeHost`, so services differ only in their API.

- **`lifecycle.Worktree`** (`worktree.go`, `worktree_staging.go`) implements every repository sentence except `Project`: the branch in context (lazy), the merge request, staging and the manifest editors, the one commit, and the recorded `GitRef`.
  - It works on a `lifecycle.WorktreeHost` (`Require`, `BranchExists`, `MergeRequest`, `OpenMergeRequest`, `Read`, `Commit`); `Read` fails with `lifecycle.ErrNotAFile` for a path that is not a file. `lifecycle.NewWorktree(prefix, host, state)` builds it.
  - Hosts that guard each file, such as GitLab, add an optional `lifecycle.WorktreeStater`.
  - `worktree_branch_name.go` names a new branch from a glob (`errInvalidBranch`); `CommitMessage` and `MergeRequestTitle(source, target)` are the texts every Git provider uses.
  - The CI asks it `RequireBranchCreated()`.
- **The manifest editors** (`manifest.go`, `manifest_gomod.go`, `manifest_maven.go`, `manifest_npm.go`) are `manifestEditor` values: `npmVersionEditor` (package.json, with `package-lock.json` and `npm-shrinkwrap.json` beside it as `Companions` when they exist: the top-level `version` and `packages[""].version`, staged in the same commit; a lockfile that is not JSON or has a non-string root version is `errInvalidManifest`), `mavenVersionEditor` (pom.xml), `goVersionEditor`/`goToolchainEditor` (go.mod). Each changes one version and leaves the rest of the file unchanged; they fail with `errNoManifestVersion` or `errInvalidManifest`.
- **`lifecycle.Runs[ID, T]`** (`runs.go`, `runs_start.go`) locates the run the expectations refer to, and is `expect`'s `Locator`. ID is `int64` for GitLab and GitHub, and the workflow name for Argo.
  - It covers `UsingWorkflow` (an empty glob selects every run), `Started`, `Expect`, `Require`/`Current`/`Known` and `GitRef`.
  - `lifecycle.NewRuns(prefix, recorder, …)` builds it from a `lifecycle.RunRecorder` (`Require`, `Record`, which pushes the run's undo), for an engine Git events never start; `lifecycle.NewRunsWithFinder(prefix, finder, …)` from a `lifecycle.RunFinder` (`Search`, `Find`, returning `[]lifecycle.RunCandidate[ID]`), for a Git engine. `prefix` is the provider's name, which the errors of both carry.
  - `Runs.One(names)` picks the one workflow a start could start, failing with `ErrNoWorkflowMatches` or `ErrAmbiguousWorkflow`.
  - The start rules:
    - `StartBranch(tree, defaultBranch)`: the recorded branch, else the default once no new branch is pending (`lifecycle.PendingBranch`, which `Worktree` is); without a branch it fails with `ErrNoStartBranch`.
    - `StartCommit()`, and `CheckHead` (`ErrCommitNotHead`).
- **`lifecycle.Undo`** (`undo.go`) holds what one scenario's provider must undo. A provider pushes an undo when it creates something: `Push` for what is always undone (a branch, a run), `PushMergeRequest` for a merge request. `Run(ctx, lifecycle.UndoOptions)` runs them last first, at most once each, joining their errors, and skips the merge requests unless `UndoOptions.MergeRequests`.
- **`expect.Expectations[ID]`** (`service/expect`; `expect.New(prefix, locator, src, folder, opts...)`) implements every workflow and job expectation: status, duration, the jobs table, existence, logs, both forms of each negation, and `Workflow`/`NoWorkflowShouldBeTriggered`. An expectation that does not hold fails with `expect.ErrNotMet`.
  - It reads, by run ID, through an `expect.Source` that the provider implements (`Run`, `Jobs`, `Log`, `Match`), in the neutral `expect.Run`/`expect.Job` model, so providers differ only in how they read.
  - It waits with `watch.Await`; a negated expectation holds when the watch expires.
  - A provider declares what it lacks with `expect.WithoutStatuses`/`expect.WithoutStages`.
  - `AwaitArtifacts` serves the workflow artifact sentences; `AwaitFinishedJobs` and `ParseJobRef(ref)` (`name, values, member`) serve the job ones, so the job rules live here, not in the providers. It waits on `watch` with `WithPoll(initial, max)` (`execution.poll`).
  - The log sentences read a job's log only once every job the reference names has finished, once per step. `Source.Log(ctx, run, job, w)` streams it to a temporary file in the scenario's folder (`service.Folder`, which `EngineState` includes). The file is capped by `execution.logs.max_size` through `expect.WithLogLimit`, wired in `newDriverFactory`, checked with `workspace.Contains`/`workspace.Matches`, and removed once checked.
  - `expect.Job.Key` carries a non-numeric ID (Argo's node IDs).
  - `UserTriggersJob` (`actions.go`) waits until the named jobs are WAITING, then hands them to the source if it is an `expect.JobTrigger`: GitLab plays them, GitHub approves them, Argo sets outputs and resumes. `expect.WithoutTriggerVariables` rejects variables at once (GitHub).

An error carries one owner prefix, added at the exported boundary: `service:`, `runtime:` for their packages, the provider's or the tool's name (`gitlab:`, `npm:`) otherwise; `lifecycle` and `expect` add the provider's prefix they were built with.

**Files.** The built-in steps download a file, check its checksum, look inside an archive (zip, jar, tar, a compressed tar such as tar.gz or tar.zst, a compressed file) and fetch a CI artifact; every file lands in the scenario's folder.
- **By alias or by source.** The alias (`as "<name>"`) is the only name a file has: only aliased files are in `{{ .Files.<alias> }}` and reach plugins. It is a key of the State (letters, digits and underscores, not starting with a digit), checked before anything is fetched. A URL or an artifact is a cache key: fetched on a miss, reused on a hit (the key is the URL plus the step's headers, sorted, or the artifact's identity), so naming the same source in a later step downloads nothing. A reference in a sentence is an alias or a URL.
- **`again`.** Only the `… is downloaded again as …` sentences fetch a source a second time; they write a new file and point the alias at it.
- **Artifacts per provider.** A GitHub run's artifact is downloaded by name (`the workflow artifact "<name>"`): the newest that has not expired. A GitLab job's artifact is a path in the job's archive, or all of them (`job "<name>" artifact "<path>"`, `job "<name>" artifacts`); a job matching several matrix members is an error for a download, and a table assertion checks every member. GitHub has no job artifacts and GitLab no workflow artifacts. Neither token reaches the artifact's storage: GitHub's signed URL is fetched without it, and the GitLab client (`gitlab.NewHTTPClient`, the graph's client with its own redirect policy) drops it, with the `Referer`, on a redirect off the API's scheme and host. An artifact fetch answered with a 404 wraps `service.ErrNotFound`, like a download. Argo Workflows does not support artifacts: those steps fail with `ErrUnsupported`.
- An entries table has the columns `entry` (a glob, required), `size` and `sha256` (an empty cell is not checked). `should contain` needs each row to match a file entry; `should contain exactly` also needs every file entry to match a row; directories are ignored.

### Integration (`internal/integration`)

The root holds the language and binds it.

- **`vocabulary.go`** declares the `sentence` type, and `vocabulary_repository.go`, `vocabulary_engine.go` and `vocabulary_toolkit.go` every method's sentence (`sentence*`, unexported), each a `sentence{text, keyword, description, example, table, gitOnly, bind}`: `text` is the expression, such as `job "{string}" should take at most {duration}`; `keyword` the usual Gherkin keyword (Given, When or Then; a hint, godog accepts any); `example` a step as written, without its keyword, any block on the next lines indented by two spaces; `table` the columns of its `{table}`; `gitOnly` whether the engine must be the repository's own CI, a `GitEngine`; `bind` the method it calls, as a `runtime.Method(...)` of the scenario's driver. `core` (`vocabulary.go`) is the one table of every sentence, in declaration order, and `coreSource` its `Source`. `vocabulary.go` also holds the decoders (`decoders()`): `service.ReadVariables`, `ReadArtifacts` and `ReadJobRows`, each a `runtime.WithDecoder`. A `{status}` needs none: `service.Status` implements `UnmarshalText`.
  - The Git-only sentences (`the workflow is started on the merge request`, `a workflow should be triggered`, `no workflow should be triggered`) are entries of `core` like the rest, with `gitOnly: true`; no list of their own exists. On an engine that is not a `GitEngine` they are bound all the same and fail with `ErrNotGitEngine` when they run.
  - An action that can pass variables has two sentences, `sentence<X>` and `sentence<X>WithVariables`, bound to the same method: the first through `omit0` (`omit0`, `omit1` and `omit2` are generic adapters that pass the zero value of the omitted trailing argument; or a closure).
  - `versionIsStaged`/`versionInIsStaged` map each staging sentence to `VersionIsStaged` with its ecosystem.
  - `TestSentenceDeclarations` parses each declaration's keyword and example as a scenario with gherkin, binds every sentence through the catalog (a method that does not fit its declaration is an error there) and runs it through the real binder and decoders against a mock `GitEngine`: the example must convert, its block must be there exactly when the sentence takes one, and the method must be called once.
  - `TestSentenceExampleMatchesOneSentence` runs every example, the core sentences' and those of plugin sentences declared in the test, against every sentence's anchored regular expression: each must match its own sentence and no other.
- **`catalog.go`** is the one catalog of sentences, Sauron's and the plugins', read by `run`, `validate` and `vocabulary` alike.
  - A `Definition{Keyword, Text, Description, Example, Source, Declaration, Columns, GitOnly, Unsupported, Bind}` is one sentence compiled against the run's `runtime.Types`: `Source` is `core` or the plugin's name, `Columns` a `{table}`'s columns and their placeholder types, `GitOnly` whether it needs the repository's own CI as the engine, `Unsupported` why the configured engine cannot carry it out (`ErrNotGitEngine`) and `Bind` the `runtime.Invoker` a scenario's step calls, given the `Scope{Driver, Shared}`.
  - A `Source` (`Definitions(ctx, types)`) discovers definitions: `coreSource`, and `plugin`'s `grpcRegistry` for the launched plugins. `AsSource(constructor)` adds a source to the fx group `sources`.
  - The `Catalog` (`Definitions`, `Check`, `Bind`) reads every source once the application has started, after the plugins have launched. Definitions are in declaration order, core first, then plugins by name. It rejects a text declared twice, naming both sources (`integration: sentence "…" is declared by both "core" and "deployer"`). `Unsupported` is set from the configuration: an engine is selected and it is not `$ref: repository`.
  - `Definitions()` keeps the unsupported ones, which the vocabulary leaves out. `Check(text)` finds the definition a step's text matches and reports `Unsupported`, else the literal values its types refuse (`Declaration.Check`, for every type; a value holding `{{` is skipped); a text no definition matches passes, so `validate` leaves it to the language. `Bind(sc, binder, scope)` binds every definition through `Binder.StepFunc`; one the scenario's driver cannot carry out is bound to fail with the reason.
- **`fx.go`** provides `newTypes` (`runtime.NewTypes` of the configuration's custom types, with `{status}` restricted to `service.Statuses` through `runtime.WithCheck`, which also sets the enum of its schema; so a plugin's `{status}` takes only those too), the catalog, the core source, the initializer and the `RunContext`. It does not include `plugin.NewFxOptions()`: `plugin` imports the integration root, never the reverse, so a graph that needs plugins adds both.
- **`initializer.go`**: the initializer implements the service layer's port, `service.ScenarioInitializer` (`func(dir service.FeatureDir, report service.FactsReporter, sc)`, see [Service layer](#service-layer-internalservice)); the root is the only part of `internal/integration` that imports `internal/service`, and the only one that knows the engine facts. It gives each scenario:
  - a `runtime.State` (`runtime.NewState`), sealed except while a step runs;
  - its folder, made in `dir(scenario.Uri)` (`scenario-*`) by the first Before hook and given to the State (`WithDir`), and removed with every file in it by the last After hook, after the driver's cleanup, whatever the scenario's outcome; a folder that cannot be made (an error from `dir` included) fails the scenario as `integration: scenario dir: …`, one that cannot be removed fails it as `integration: remove scenario dir: …`;
  - a `runtime.Binder` with the decoders, the dynamic values' resolver and the State's step scope (`Open`/`Seal`);
  - one `builtin.Driver` from the `builtin.DriverFactory`, every sentence bound to it by `Catalog.Bind(sc, binder, Scope{Driver, Shared})`;
  - with the driver, an AfterScenario hook that calls `Driver.Cleanup` on a ctx cut from the scenario's cancellation, with `lifecycle.UndoOptions{MergeRequests: execution.post_execution_cleanup.enabled}`; a failure fails the scenario as `integration: cleanup: …`;
  - then an AfterScenario hook that calls `Toolkit.Cleanup` (it removes the started containers), on the same kind of ctx, before the folder is removed; a failure fails the scenario the same way;
  - a hook on the State (`State.OnFactsChange`) that reports the scenario's engine facts to `report` as soon as a step changes them, so a run's URL shows while the step that found it still waits on it: the State's `GitRef` (branch, commit, merge request, last event and its time) and every run seen so far, as the State keeps only the last `Workflow` (a run is added when no listed run has its id). Nothing is reported when nothing changed, nor for a scenario whose setup failed; the providers know nothing of it, and `runtime` only calls what it was given;
  - the plugins' sentences, which are catalog definitions like the rest.

  A scenario that cannot be bound fails before its first step, with the cause.
- **`runtime`** is how a step runs (`binder.go`, `binder_decoder.go`, `binder_godog.go`, `declaration.go`, `declaration_fill.go`, `parameter_types.go`; dynamic values in `dynamic_values.go`, `dynamic_values_data.go`, `run_context.go`; `state.go`). It is generic: what is service-specific is injected.
  - `Types` (`parameter_types.go`; `NewTypes(custom, opts...)`, `All()`, `WithCheck`) is the one registry of placeholder types, a `ParameterType{Name, Description, Schema, Builtin}` each. The built-ins (every `expression.Names()` entry and the blocks `table` and `docstring`) are defined once, with their literal (the regular expression of a bare value, or of one item of a list), whether a sentence may quote them, conversion, description and JSON Schema side by side; a test requires one for every built-in name of the SDK. `All()` is every type by name, which is what the vocabulary lists.
  - `Declaration` is built by `Declare(expression, types)`, the only way to compile one: the anchored regular expression from the expression's words, with one capture group per parameter. A parameter's group takes its type's literal, or, between quotes when `Parameter.Quoted`, any escaped text; either way also any run of text holding an action (`{{…}}`) between chunks without whitespace, comma, quote or brace. `{docstring}` and `{table}` capture nothing: they stand for the step's colon. `Declare` fails on a parameter type with no capture and on a quoted placeholder whose type is not text, custom types included. It compiles each bare value's literal, anchored, once: the value fills its template, a bare value that held `{{` must still match it, then it converts and is checked. `Declaration.Check(captures)` checks the literal value of every parameter against its type's check; one that holds `{{` is only parsed as templates.
  - Custom placeholders: a custom type of the configuration decorates its base built-in type (`string`, `int`, `float`, `bool`, or `enum` for a string with an `enum`): it is written, filled and converted as the base and checked only by its `Type.Checker()`; its schema is the keywords the configuration sets. A `WithCheck` on a built-in does not carry over to custom types over that base. An undefined name fails as `runtime: "<text>": {name} is not a type the configuration defines`; Sauron's own sentences, declared against the built-ins alone in `TestSentenceDeclarations`, cannot use one.
  - `Binder` (`NewBinder(resolver, opts...)`, `StepFunc(declaration, invoker)`) has one path to godog: it gives a step function that takes only strings and the block (`binder_godog.go` converts a godog table or doc string to `step.Table`/`step.DocString`), fills each value through the `Resolver`, and hands the values to an `Invoker` inside the step scope (`WithStepScope`). An `Invoker` is `runtime.Method(fn)`, which adapts a typed Go method (decoding with `WithDecoder` or converting with `step.Convert` to its parameters), or an `InvokerFunc(ctx, values)` that takes the filled values as they are, which is what a plugin's sentence is.
  - A value that does not convert or decode fails the step as `{placeholder}: …` before the function runs. A parameter takes a value of its own type, of the same basic kind (an `int64` to an `int`), or, from a string, a type that unmarshals text (`step.Glob`, `service.Status`). A defined type other than the value's, such as a named string, needs a decoder or `UnmarshalText`; binding refuses one with neither, and a method that does not fit its declaration, when a scenario is bound (it fails in `Before`, with the cause; `TestSentenceDeclarations` guarantees it never happens to a core sentence).
  - `Format` writes a value back as a step would write it, so it converts back to the same value; templates see shared values written this way.
  - `DynamicValues()` lists every field the template data has, with its description, by running the real `data()` on a source where every namespace is filled (`<name>` and `<key>` stand for map keys); a test checks each path has a description and none is unused.
  - Dynamic values: `NewResolver(source, rc)` returns the `Resolver`: `text/template` with `missingkey=error`, the parse tree checked for logic and functions outside the allowed set, parsed templates cached. `RunContext` (`NewRunContext(cfg)`, provided by the graph) is what every scenario of a run reads alike: the parameters, `Configuration.Public()`, the repository and the engine. The template data comes from the State's public reads; a namespace not produced yet is absent, so using it fails, naming it.
  - `State` (`NewState()`) is the scenario's State, the one implementation of the roles and of `step.Values`: values normalised and cloned in and out (`step.Normalize`/`step.Assign`; keys must be identifiers, `step.ErrKey`). A value set as a named string or int is kept as a `string` or `int64`, so `Get` gives it back to a named type only through `UnmarshalText`. A write while no step runs fails with `runtime.ErrSealed`. It is also `step.Files`: the scenario's folder (`WithDir`, `Dir`) and the files in it by name (`GetFile`, `SetFile`, `UnsetFile`, `Files`); `SetFile` resolves the path in the folder with `step.ResolveFile` and is sealed like `Set`, and `UnsetFile` forgets the name only.
  - It shadows the standard library's package; alias one of them in a file that needs both.
- **`builtin`** holds the built-in providers, compiled in and run in process.
  - `NewFxOptions` provides one `newDriverFactory(cfg, hc)`. It has one switch on the repository kind, which builds that Git host's client on the graph's `*http.Client`, and one on the engine kind; it fails with `builtin.ErrNoRepository` when no repository is configured, and on an unknown repository or engine kind, naming it (`builtin: repository: unknown kind "…"`, `builtin: engine "…": unknown kind "…"`); no kind falls back to another. No client is in the graph.
  - `driver.go` defines `Driver`: a `service.Repository`, a `service.Engine`, a `service.ArtifactSource` and `Cleanup(ctx, lifecycle.UndoOptions)`, in one value. Each scenario's driver is:
    - the provider's `CI` for `$ref: repository`, or when no engine is selected;
    - otherwise, the provider's `Repository` paired with Argo (`simpleDriverImplementation`, not a `GitEngine`), whose `Cleanup` undoes the engine's runs, then the repository's. The Argo client is built once per run; each scenario gets its own engine.
- **Git providers** (`builtin/gitlab`, `builtin/github`):
  - `Repository` (`NewRepository(client, state)`, `repository_*.go`) is a `lifecycle.Worktree` over the provider's `host`, with the client and a private `State`, which holds the project (`requireProject()`) and the `lifecycle.Undo`. `Cleanup(ctx, opts)` runs that stack.
  - `CI` (`NewCI(client, downloads, state)` on GitHub, `NewCI(client, state)` on GitLab, `engine_*.go`) is the `service.GitEngine`. It embeds `*Repository`, `expect.Expectations[int64]` and `*lifecycle.Runs[int64, search]`, read through its `source` and `finder`, so it shares the repository and its cleanup by construction.
  - GitLab holds client-go's `*gl.Client`; GitHub holds go-github's `*gh.Client` (`github.com/google/go-github/v93`). GitLab's `engine_*.go` are `engine_artifacts.go` (every artifact sentence and the `ArtifactSource`), `engine_source.go` (source, job listing, `matchesRef`, `jobLog`), `engine_manual.go`, `engine_lookup.go` and `engine_actions.go`; `github.ErrNoDeployment` lives in `engine_source.go`.
  - The undos: delete the new branch, close the merge (pull) request, cancel a pipeline or run that has not finished.
- **Argo** (`builtin/argo`) is an engine only (`NewEngine(client, state, refParameter, workflows)`). `workflows` is the UI's URL of the namespace's workflows (`<url>/workflows/<namespace>/`), which a workflow's URL extends; it comes from `argo.WorkflowsURL(url, namespace)`, which the driver calls.
  - It submits a WorkflowTemplate with the recorded branch or commit SHA in `refParameter`.
  - It reaches the Argo Server's REST API through its own `argo.Client` (`HTTPClient`), because the Go SDK would pull in Kubernetes.
  - Steps are the nodes that run (pods, suspends, retries). A suspend with no duration is a MANUAL step.
  - Logs come from the step's pod, named as Argo names it (`podname.go`).
  - `Cleanup` stops the workflows it submitted that have not finished (`Client.Stop`).
- **The toolkit and the workspace** are the built-in file steps.
  - `service/workspace` is a scenario's `Workspace`: it maps each source's key to the file fetched (`workspace.go`, with `Options` and `LimitWriter`), and `Fetch(ctx, Source{Key, Name}, alias, fetch)` writes a key's file once, while `FetchAgain` writes a new file and re-points the alias (the `… again` sentences). A file is written to `<scenario folder>/files/<n>/<original name>` as `.part`, renamed when complete, truncated at each attempt, capped at `max_size`, retried with a doubling backoff. It points the alias with `SetFile` only when one is given. Scenario files are real OS files, which steps and plugins share by path, so it uses `os` and no injected filesystem. The package also holds the one HTTP failure handling (`retry.go`, `redact.go`): `StatusError(code, err)` (a 404 wraps `service.ErrNotFound`, a 429 or 5xx is `Retryable`, any other is returned as is), `RetryableReads(r)` (a read of a body cut short is retryable, a failed write is not), `LimitWriter(w, limit)` (the one bounded buffer, used for npm packuments at 64MiB and Maven checksum files and `maven-metadata.xml` at 1MiB, failing with `ErrTooLarge`), and `Redact`/`RedactURL` (no URL user, query or fragment in a message or a log). `scan.go` holds the streaming text checks: `Contains` reads 32KiB chunks keeping the last `len(text)-1` bytes, so a text across two reads is found; `Matches` uses `regexp.MatchReader` over a 32KiB `bufio.Reader` and reports a read error unless it matched first. Neither holds more than a chunk (and the text), so the toolkit checks a scenario file or an archive entry without loading it; the run output's checks use them too.
  - `builtin/http` (`Downloader`: server matching, credentials set on the request, stall timeouts, the redirect policy), `builtin/checksum`, `builtin/archive`, `builtin/maven`, `builtin/npm`, `builtin/image`, `builtin/process` and `builtin/container` are the tools; `newToolkitFactory(cfg, build, hc, log)` builds them once (`build` gives the environment prefix the runner refuses, `cfg.Host` the files `http.New` and `npm.New` read; `http.New` takes `cfg.HTTP`, the repository token and the name of `registries.maven`'s server). They and the providers never import each other: `builtin/toolkit.go` joins them, the providers through `service.ArtifactSource` (`WorkflowArtifact`, `JobArtifact`, `JobArtifacts`, each an `Artifact{Key, Name, Size, Digest, Fetch}`), which the driver embeds.
  - `builtin/archive` is one engine plus small format packages. The engine (`archive.New(limits, formats...)`, an `*Archiver`) holds everything written once: the table matching and globs, `Read` and `Extract`, the limits and the capped reads, and the safety rules (`..`, absolute names, symbolic and hard links, devices and pipes). It detects the format from the first `archive.HeadSize` (512) bytes, picking the first format, in the order given, whose `Detect` accepts them; when none does, it asks each format that is also an `archive.TailDetector` (`DetectFile`, on the whole file), which is how `zip` finds a zip behind a prefix. An `Archiver` checks each archive once per scenario: the check is a pass that reads no content, checks every entry and records the format, the file entries (the last of each name) and the verdict. It is reused while the file keeps its path, size and mtime, and a refused archive stays refused. Entry checks and tables without a size or digest use the check alone; a table that checks content makes one pass that reads it; `Read` and `Extract` make one pass after the check, which stops at the entry, so nothing is written from an unsafe archive. An operation that reuses the check is charged what the check inflated, so it passes or fails `max_extracted_size` as if it had made that pass. A failure that is not a verdict, such as a cancelled step, is checked again. `Read(ctx, path, entry, use)` hands `use` the entry's content as a stream, straight from the archive, readable only during the call and counted against `max_extracted_size`; an error from `use` is named by the entry. `Extract` is `Read` copying to a writer. A format is only an `archive.Format` (`Name`, `Detect`, `Open`) whose `archive.Reader` walks its entries. `Open` gets the operation's `*archive.Budget`, one `max_extracted_size` shared by all its passes: a format that inflates the archive reads what it inflates through `archive.Limit`, which counts every byte it inflates, read by the engine or not. The engine also counts what it reads of the entries against `max_extracted_size`, apart from what was inflated: those bytes were mostly inflated already, but a format can make up bytes it never inflates, as a tar's sparse holes. An `Entry` marked `Meta`, such as a tar's global header, counts toward `max_entries` and is otherwise skipped; a `StreamFormat` can also be read front to back (`OpenStream`), on the same budget. Every `Archiver` method takes the step's ctx first, and so do the contracts (`Detect`, `Open`, `OpenStream`, `DetectFile`), so a library that takes one gets the caller's; `Reader.Walk` takes none: the engine checks the ctx before each entry and before each read of an entry's content, and `archive.Limit(ctx, r, budget)` before each read of what a format inflates, so a cancelled step stops within an entry, or within a compressed tar's skip of an entry no one reads, not only at the next one. The formats import `archive`; `archive` imports none.
    - `archive/zip` (`zip.Format{}`, also a `TailDetector`) is the zip family. A jar, a war and an ear are zips, so they need no format of their own.
    - `archive/tar` (`tar.Format{}`, a `StreamFormat`) is the only tar reader, plain or inside any compression. It reads v7, ustar, pax and GNU tars, a GNU sparse file as a regular file, and a pax global header as an `Entry` marked `Meta`. It detects the ustar magic, else a first block that is a v7 header with a valid checksum or all zeros (an empty tar), so such a tar inside a compression is read as a tar.
    - `archive/codecs` is the compressions, in one package: the contract and the composition every codec reuses (`codecs.go`), gzip (`gzip.go`) and the codecs over `github.com/mholt/archives` (`mholt.go`). `codecs.New(codec, inner ...archive.StreamFormat)`, a `StreamFormat`, composes one compression, a `codecs.Codec` (`Name`, `Extension`, `Detect(ctx, head)`, `NewReader`), with the stream formats it may hold: a tar.gz is `codecs.New(codecs.Gzip{}, tar.Format{})`. It holds, once, what every compression shares. It decompresses through `archive.Limit` and keeps the decompressor's first error (an lz4 stream fails when read again after `io.EOF`, as `bufio` does), hiding its `io.WriterTo`. It hands what it inflates to the first inner format that accepts its first `archive.HeadSize` bytes, whose reader then also closes the decompressor, or else holds one entry, named by the codec when it is also a `codecs.Namer` (`EntryName(head)`, the name the stream records), else by the file's name without the codec's `Extension()`, else `content`. Only stream formats go inside, as a zip needs random access. Each composition is also an `archive.TailDetector`: once no head is accepted, a codec that is also a `codecs.FileDetector` (`DetectFile(ctx, file)`) is asked about a file whose name ends in its `Extension()`, in any case, which is how brotli is found when its head shows nothing.
      - `codecs.Gzip{}` is gzip, read with the standard library's `compress/gzip`, and a `Namer` from the header. The trailer's declared size is not read.
      - `codecs.Library()` is the compressions of `github.com/mholt/archives`, pinned at v0.1.5, as `Codec`s: zst, xz, bz2, lz4, sz, mz and br, detected in that order by the library's `Match(ctx, "", head)` with the caller's ctx. Brotli has no magic number, so the library guesses it from a trial decompression and it goes last; that guess needs the first 512 bytes to inflate to 1KiB, which an incompressible content's do not, so the brotli codec is also a `FileDetector` that accepts a whole file whose first 64KiB inflate, to at most 64KiB, without a decoding error, running out of input counting as no error (a random file passes about one time in twenty, hence the name it also needs); gz is `Gzip`'s; zlib's two-byte header is too weak a sign to try; lzip is not offered, because the library's reader (`sorairolake/lzip-go` v0.3.8) panics on a file shorter than its trailer and reads the whole file into memory before inflating any of it. It reads no tar, `archive/tar` does, so a tar's pax global headers count toward `max_entries` again; while the library's tar extraction read compressed tars, it dropped them before the engine saw them. Its decoders refuse a window over a fixed cap before allocating it. The cap is not `max_extracted_size`: a stream declares the window its encoder chose, whatever the size of its content, so a small file written with a default window would be refused under a small limit; the budget bounds the output, the cap the memory. zstd decodes on the caller's goroutine, with buffers grown as needed (`zstd.WithDecoderConcurrency(1)`, `WithDecoderLowmem(true)`), and refuses a frame declaring a window over 128MiB (`WithDecoderMaxWindow`), the zstd CLI's own decoding limit, which only `--long` streams exceed; the library reads xz with `github.com/mikelolasagasti/xz` (v1.0.1), not `github.com/ulikunitz/xz` (v0.5.15), which it only writes with. That reader allocates the whole dictionary a stream declares, up to the cap the library opens it with, the reader's default of 64MiB, `xz -9`'s dictionary, and a stream declaring a larger one fails (`xz: LZMA2 dictionary size exceeds max`) before it is allocated. Both errors are wrapped to name the cap (`the stream needs a window over the 128 MiB the decoder allows`). The other decoders keep the library's settings. Adding the library raised `github.com/andybalholm/brotli` (v1.3.0, `// indirect` in `go.mod`) and `github.com/klauspost/compress` (v1.20.5) to their latest versions; `klauspost/compress` and `mikelolasagasti/xz` are direct requirements, as `codecs` configures them, and so is `ulikunitz/xz`, which its tests write xz streams with. The toolkit's tests also read a tar.zst, a tar.xz and a tar.br the CLIs wrote at their defaults (`builtin/testdata`), under a 1MiB `max_extracted_size`.
    - The toolkit lists the formats once (`archiveFormats`) and builds each scenario its own `archive.New(cfg.Archive, zip.Format{}, tar.Format{}, codecs.New(codecs.Gzip{}, tar.Format{}), …)`, followed by `codecs.New(c, tar.Format{})` for each `c` of `codecs.Library()`, in that order: an unsupported file names `zip, tar, gz, zst, xz, bz2, lz4, sz, mz, br`.
    - A later capability specific to a type, such as a jar's manifest check with its own sentences, composes the engine instead of copying it: it builds `archive.New(limits, zip.Format{})` and reads the file it cares about with `Archiver.Read(ctx, path, "META-INF/MANIFEST.MF", use)`, so it keeps the same limits and safety rules.
  - **The ecosystem tools** are flat packages that never import each other; the toolkit joins them through consumer-side interfaces (`resolver`, `imageReader`, `runner`, `containers`, beside `downloader`, `hasher`, `archiver`), each mocked in `mock_based_*_test.go`.
    - **Packages** (`toolkit_packages.go`): one `resolver` (`Resolve(ctx, coordinate) (Resolved, error)`) per ecosystem, chosen by the `{maven|npm}` value from a map built once in `newToolkitFactory`; existence, waiting and download are written once over it. `Resolved.Verify` hashes the bytes while `Workspace.Fetch` writes them, and a mismatch is `builtin: integrity`. `verified(fetch, name, verify)` (`toolkit_artifacts.go`) is the one check, used for a package's `Resolved.Verify` and for an artifact's published sha256 digest (`sha256Verify`).
      - `builtin/maven` (`maven.New(repository, getter)`; an empty repository is Maven Central) parses the coordinate, resolves a SNAPSHOT through `maven-metadata.xml` (`snapshotVersions` matched on extension and classifier, else `timestamp-buildNumber`, else the literal file) and proves a file exists with a GET that stops after its first byte. A checksum file or a `maven-metadata.xml` over 1MiB fails with `workspace.ErrTooLarge` instead of being read whole.
      - `builtin/http` holds what reads `settings.xml` (`settings.go`, beside `netrc.go`): the `maven` security type and the mirror lookup (`Downloader.MavenRepository()`: `registries.maven.server`'s URL, else the mirror's, else empty; the mirror's `<server>` is added as an implicit http server). It is read once in `http.New`. A malformed file, an encrypted password or an unset `${env.X}` in the mirror's entry does not stop the start: `MavenRepository()` returns the error, and the Maven registry fails each Maven step with it, so a run with no Maven step is unaffected (one in a `maven` server's entry still fails the start). A 404 wraps `service.ErrNotFound`, which is what the poll keeps waiting on.
      - `builtin/npm` reads the packument and the host's client configuration. One reader per file kind (`npmrc.go`, also pnpm's `rc`; `yarnrc.go`, both Yarn formats) produces a `source` (`config_chain.go`: a registry per scope and credentials per host prefix), and `config_files.go` composes the sources of `registries.npm.client` into a first-wins `chain`. The packument and the tarball both go through `Downloader.DownloadAuthorized(ctx, url, authorization, headers, w)` (which `Download` calls with none), so they share its timeouts, its size error and its 404 mapping; `authorization` is the `.npmrc` credential (`Resolved.Authorization` carries it to the tarball), which the downloader would refuse as a step's header, and a matching `http.servers` entry wins over it.
    - **Waiting** is one helper, `await[T](ctx, poll, wait, probe)` (`toolkit.go`), the same `watch.Until` loop `service/expect` uses, on a ctx bounded by `pull_wait` (0 probes once). Only `service.ErrNotFound` and `workspace.ErrRetryable` (what `workspace.StatusError` marks a 5xx or a 429 with, and each tool a transport error) keep it polling, at the `execution.poll` interval; any other error is returned as itself. Beside it, `absent[T](found, err, exists)` is the one negation rule of `PackageShouldNotExist` and `ImageShouldNotExist`: `ErrNotFound` is success, another error fails, a found value is `ErrNotMet`. The registries' `max_attempts` and `backoff` are applied by decorators over the resolver and image reader (`toolkit_retry.go`).
    - **Images** (`toolkit_images.go`): `builtin/image` (`image.New(transport, platform)`, a `Reader`) is the one place that imports `go-containerregistry`. It reads the manifest and the config through `authn.DefaultKeychain`, over the client's transport (so `http.tls` and `http.proxy` apply). It makes a single attempt: the library's own retry is off, and the toolkit retries.
    - **Runs** (`toolkit_runs.go`, which holds both `Commands` and `Containers`, sharing `record` and the last result): `builtin/process` (`process.New(cfg.Execution.Commands, envPrefix)`, a `Runner`; the only importer of `os/exec`, with the plugin launcher) starts a program in its own process group, closed stdin, the allowlisted environment and a capped output. A cancelled run gets SIGTERM, then SIGKILL after 5s; the group is always killed after the process exits. Each local run gets `os.MkdirTemp(<scenario folder>, "run-*")` (it fails before the folder exists), and the toolkit chmods the file and picks java (`javaOf`). Every run replaces the toolkit's one **last result**; a run that fails clears it.
    - **Containers:** `builtin/container` takes a `runner` and builds the provider's arguments (the provider is a binary name, not a type per CLI). The toolkit gives it the same `process.Runner`; the CLI's engine variables travel in `Command.Env` (`clientEnv` in `container.go`), so they reach the CLI and never the local runs. The scenario id behind the names and the label is `crypto/rand.Text()`, one per toolkit. `Toolkit.Cleanup` removes every started container.
  - **Downloads, checksums, archives and artifacts** (`toolkit_downloads.go`, `toolkit_checksums.go`, `toolkit_archives.go`, `toolkit_artifacts.go`) hold the sentences of those contracts; `toolkit.go` keeps the `Toolkit` contract, the factory, the `toolkit` struct, `await` and `absent`.
  - **Files** (`toolkit_files.go`) holds the `service.Files` sentences and the `textCheck` constructors. A checksum-file sentence resolves its subject (file, workflow or job artifact) first and the checksum file second. The job-artifact helpers are `one`/`every`/`onOne` over a `findArtifacts` closure.
  - **Hashes:** `service.Algorithm.New()` is the one hash table; `checksum` derives digest lengths from it, and maven's `sidecars` and npm's `sriAlgorithms` are only the strongest-first preference order.
  - `builtin/http` reads the host's credential files through `hostfiles.go` (`hostFiles`, `readHostFile[T]`, `once[T]`), each read once on first use. `npm.New` does not re-validate `registries.npm.server` (config does), and `expand` reports every unset `${VAR}`.
  - The `Toolkit` (`Downloader`, `Checksum`, `Archive`, `Artifacts`, `Packages`, `Files`, `Images`, `Commands` and `Containers` contracts) is built per scenario by the initializer on its workspace, State and driver, and given to the sentences as `Scope.Tools`. A built-in step may write `.Values` through `ValueState` (a checksum or an entry saved).
- **`plugin`** is Sauron's side of the extensions, which run over HashiCorp go-plugin against `plugin-sdk` (see [Plugins](#plugins-internalintegrationplugin)).

### Plugins (`internal/integration/plugin`)

The plugin's side, what a plugin author imports, is the `plugin-sdk` module ([plugin-sdk/README.md](../plugin-sdk/README.md)).

- **`internal/integration/plugin`** is Sauron's side, and owns the client. A plugin has two stages. The `launcher` (`launcher.go`) starts the binary, with none of Sauron's environment, and shakes hands with `protocol.Handshake`; it does not configure. The `pluginExtension` it returns reads `Capabilities` (the sentences, with each one's description and example) straight away, and `Configure(ctx, extension.Configuration)` sends the settings and the trace broker ID separately (the plugin's Factory builds its extension then); only after it `Execute` invokes `Request.Method`.
- **`grpcRegistry`** (`registry.go`) is the plugins' `integration.Source`, built from the declared `plugins`:
  - It resolves each plugin's file when the graph is built; `newLauncher` provides the `launcher`, the function that launches a plugin by name and path, which graph tests replace with `fx.Decorate`.
  - On fx start it runs two stages. **Launch:** plugins launch concurrently on the application's `pond.Pool` (one task per plugin, so `execution.concurrency` bounds how many start at once), the `launcher` then `Capabilities`; the launched list and the capabilities are in name order. **Configure:** only in a graph that has `plugin.WithConfigure()`, each launched plugin with its own `settings`, in name order, once all have launched. Every start failure is reported (joined, in name order), and every plugin that started is stopped when any fails; settings a plugin refuses fail the start the same way. On fx stop it closes every launched plugin, configured or not.
  - `Definitions(ctx, types)` declares each sentence against the given `runtime.Types` (a parameter type Sauron cannot capture, or a custom type the configuration does not define, fails the start, naming the plugin and the sentence). Each definition has keyword `Then` and the plugin's name as source, no columns, and a bind that is an `InvokerFunc` calling `Execute` with the operation, the filled values the State's snapshot, and its files with its folder. It applies the response's changes to the State, then its file changes, each in order, before the step ends; then the response's `Error` fails the step.
  - `plugin.NewFxOptions()` provides the registry, launching with the application and sending no settings, and adds it to the catalog's sources; `plugin.WithConfigure()` adds the Configure stage and builds the registry even when nothing else in the graph needs it. `run`'s graph has both; the validate and vocabulary use cases have only the first (validate's tests send the shared test plugin the setting it refuses, which pins that). A graph includes `NewFxOptions` once.
- **Plugin traces are relayed through Sauron** (the plugin's half is in the SDK's [Protocol](../plugin-sdk/README.md#protocol)):
  - When Sauron records traces, its telemetry provides a `telemetry.Relay`. In `Configure`, the client serves the OTLP `TraceService` on a go-plugin broker ID (`trace_relay.go`) and sends that ID in `ConfigureRequest.trace_broker_id` (0 means traces are off). Plugins therefore send no spans before `Configure`: the launch stage is not traced by them.
  - Sauron converts the received OTLP spans and ends them on its own span processors, as if they had ended in Sauron: each is written at once to its trace's `traces.jsonl`, and, when `OTEL_TRACES_EXPORTER` names an exporter, batched and exported with Sauron's own spans, on the console too.
- **A plugin's stderr is logged through Sauron's logger** (`logger.go`): `newHCLogger` gives go-plugin an hclog `InterceptLogger` whose own output is discarded and whose one sink, `zapSink`, writes each line go-plugin parses (its own and a plugin's hclog JSON lines) as one zap entry: the line's level, logger name `plugin.<name>.<binary>`, its message, and each key/value as a field under its own key, so a string `trace.id` routes it as any of Sauron's lines. The sink drops Trace lines and what `log.level` does not enable; the intercept logger is at Debug when `log.level` is debug, else Info, and go-plugin skips a plugin's lines below it. Plugins get no level setting. A line that is not hclog JSON reaches the sink whole, as the message of a Debug line.

## CI

`ci.yaml` calls `.github/workflows/cli.yaml` (see the root [CI](../README.md#ci) for when): lint with a tidy check; tests on Ubuntu and macOS; static binaries for macOS and Linux on amd64 and arm64, cross-compiled on Ubuntu; a CycloneDX SBOM per binary, scanned with trivy (`make cli/scan`), where a known HIGH or CRITICAL vulnerability fails the job. The integration tests run after it, on Ubuntu, with the `linux_amd64` binary. macOS binaries are not signed yet.
