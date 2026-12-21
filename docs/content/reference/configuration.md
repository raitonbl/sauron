+++
title = "Configuration"
description = "Every key of the configuration file, with its type, default and environment variable, what each part of the file declares, checks and refuses, and a project's index and values files."
weight = 30

[extra]
kind = "reference"
audience = ["operator"]
+++


The operator writes the configuration file. It is the file `--config` names, else `configuration.yaml` or `configuration.json` in [home](#home). How a value reaches a key, which keys each command needs and how a value's type is checked are in [Configuration](@/concepts/configuration.md).

## Configuration {#configuration}

**The file** opens with a header, and every setting goes under `spec` ({{ <ref id="ADR-0003" /> }}):

```yaml
apiVersion: sauron.raitonbl.github.io/v1
kind: Configuration
spec:
  repository:
    kind: gitlab
    url: https://gitlab.example.com
    token: glpat-…            # prefer SAURON_REPOSITORY_TOKEN: the token is then neither in a file that may be committed nor in the shell history, as --repository-token puts it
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
    scenario_timeout: 45m
    post_execution_cleanup:
      enabled: true
  log:
    level: info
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

- A missing or other `apiVersion` or `kind` is an error naming the expected value (`config: invalid: <file>: apiVersion "<got>" is not sauron.raitonbl.github.io/v1`, `… kind "<got>" is not Configuration`).
- A top-level key other than `apiVersion`, `kind` and `spec` is an error (`… <key> is not apiVersion, kind or spec: every setting goes under spec`); `spec` must be a mapping. A header with no `spec` gives the defaults.
- The header and the `spec` level exist only in the file. Every key path on this page (`execution.scenario_timeout`, `types.<name>`) is relative to `spec`, and is the path the environment and `--set` use.

Every key the file can set, with its type, its default and the environment variable that sets it:

{{ <configuration /> }}

## repository {#repository}

Exactly one, with `kind` (`gitlab` or `github`), `url` and `token`; only `run` requires the token ([What a command needs](@/concepts/configuration.md#what-a-command-needs)). What the token must be allowed to do: [Permissions](@/reference/permissions.md#github) for GitHub, [Permissions](@/reference/permissions.md#gitlab) for GitLab.

- Overridden by `--repository-{kind,url,token}`.
- GitLab with no `url` is gitlab.com.
- GitHub with no `url`, `github.com` or `api.github.com` is the public service; any other url is GitHub Enterprise.
- The `url` carries no credentials, from whichever source: one with a user or a password fails the load (`config: invalid: repository.url: holds credentials: set repository.token`), and one that does not parse too (`repository.url: not a URL`). Neither message quotes the URL, since the load fails before anything masks it. Its scheme and host are not checked.
{% raw %}
- `commit_message` is the message of the commit each scenario pushes, written as a [dynamic value](@/reference/language.md#dynamic-values) is, with the same functions. Its default is `test(sauron): change made by sauron-cli execution {{ .Execution.Name }} ({{ .Execution.ID }})`. It may name only `.Execution.Name` (the run's or the execution's name, see [`sauron run`](@/reference/commands.md#sauron-run)), `.Execution.ID`, `.Project`, `.Feature.Name` and `.Scenario.Name`: never a parameter, a value a step saved or the configuration, since a commit's message stays in the repository's history, where nothing can mask it.
  - `run`, `check` and `sauron` check it when they load the configuration: an empty one fails with `config: invalid: repository.commit_message: is empty`, and one that names another field or breaks the rules of a dynamic value with `config: invalid: repository.commit_message: runtime: dynamic value "<text>": <reason>`.
  - Each control character of a field's value, such as a line break or a tab, is written as a space, so a name cannot add a line to the message.
  - Should it still fail when a scenario starts, the scenario fails before it pushes anything: `integration: commit message: <reason>`, or `integration: commit message: renders empty` when the message holds nothing but spaces.
{% endraw %}

## engines {#engines}

Named. The scenarios of a command run on one engine: the one `--engine <name>` names (it must be configured), else the one marked `default: true` (any engine may, at most one), else the only engine configured. With none of these, `run` and `check` fail (`config: invalid: engine: argo, gitlab-ci are configured and none is default: pass --engine or mark one default: true`, for two engines), and `show vocabulary` and `export vocabulary` fail with `vocabulary: the vocabulary depends on the engine; set --engine`. Each engine is either:
- `$ref: repository`, the repository's own CI; or
- `kind: argo-workflows`, with a required `url`, `namespace` and `refParameter` (the template parameter that receives the branch or commit SHA), and an optional `token`. The `url` carries no credentials, as the repository's (`engine "<name>": url: holds credentials: set token`, `engine "<name>": url: not a URL`, the URL never quoted); its scheme and host are not checked; its RBAC: [Permissions](@/reference/permissions.md#argo-workflows).

## execution {#execution}

- There is no `concurrency` key: the scenarios that run at once are the run's own, `run --max-concurrency` or the maximum concurrency of an execution made in the web app, 1 by default and at most the machine's logical CPUs (see [`sauron run`](@/reference/commands.md#sauron-run)). A key `concurrency` under `execution`, or under an engine, is an unknown key and fails the load (`config: invalid: engine "argo": unknown keys concurrency`).
- `logs.max_size`: the most one job log file may hold; a log over it fails the step with `job <name> log: more than execution.logs.max_size (<n> bytes)`.
- `poll.initial` and `poll.max`: how often a waiting step probes. The first probe is immediate, the interval doubles up to `max`. It drives the expectation waits and the `pull_wait` waits.
- `scenario_timeout`: how long a scenario may take.
- `post_execution_cleanup.enabled`: whether the merge requests a scenario opened are closed once it has run; one it names with `the merge request {int} is open` is never closed. The rest of the cleanup always happens, passed or failed, timed out or interrupted: the new branches are deleted, and unfinished pipelines, workflow runs and Argo workflows are cancelled or stopped. A commit on an existing branch is never undone.

## web {#web}

`web.execution_cache.number_of_records` and `web.execution_cache.maximum_duration` bound the executions the web app keeps for each project ([Executions kept](@/concepts/web-app.md#executions-kept)). Only the web app uses them; `run` and `check` keep nothing.
- `number_of_records` is the most finished executions kept for a project: 10 unless set, and at least 1, or loading fails with `config: invalid: web.execution_cache.number_of_records 0: must be at least 1`.
- `maximum_duration` is the longest a finished execution is kept, written as a duration (`72h`): 72 hours, which is 3 days, unless set, and positive, or loading fails with `config: invalid: web.execution_cache.maximum_duration 0s: must be positive`.

`web.port` is the port of `127.0.0.1` the web app listens on ([How it is reached](@/concepts/web-app.md#how-it-is-reached)).
- 7878 unless set, so the address stays the same and can be bookmarked.
- Overridden by `--port`.
- From 1 to 65535, or loading fails with `config: invalid: web.port <value>: must be between 1 and 65535`.

## plugins {#plugins}

Every plugin must be declared, by name, under `plugins.<name>`: [Set a plugin's settings](@/tasks/set-a-plugins-settings.md) declares one.

- `file` is required: an absolute path, or one relative to `<home>/plugin/`. It must exist and be executable, or every command that launches the plugins fails, naming the plugin.
- `settings` is optional, and checked against the plugin's schema.
- Keys are read in lower case, so plugin names and setting keys reach the plugin in lower case (`authToken` arrives as `authtoken`).
- **The schema:** each plugin declares the settings it takes, with their types (string, number, bool, list of strings, object), which are required and which are sensitive (the SDK's [Settings schema](@/reference/plugin-contract.md#settings-schema)). A plugin whose schema breaks the SDK's rules fails the launch, naming the plugin (`plugin "<p>": plugin: capabilities: schema: attribute "<path>": <reason>`), in every command.
- **Types:** text is parsed to the declared type, whatever its source. A number is any YAML number, or text written as one (`3`, `-2.5`, `1e3`); a bool is a YAML bool, or the text `1`, `t`, `T`, `true`, `True`, `TRUE`, or `0`, `f`, `F`, `false`, `False`, `FALSE`. So `--set plugins.vault.settings.retries=3` and `retries: "3"` in the file are both the number 3. A list or an object is never parsed from text. The plugin receives a number as a float64; an absent optional setting stays absent, and nothing has a default.
- **Variables:** a string, number or bool setting may be set by `SAURON_PLUGIN_<NAME>_<PATH>`, the plugin's name and the setting's dotted path in upper case with every character outside `A-Z0-9` read as `_` (`vault`'s `auth.token` is `SAURON_PLUGIN_VAULT_AUTH_TOKEN`). It wins over the configuration, whether the file has the key or not, and creates the objects above it.
  - Text that does not parse: `plugin "vault": settings: SAURON_PLUGIN_VAULT_RETRIES: not a number` (or `not a bool`).
  - A list is set only in the configuration: `plugin "vault": settings: SAURON_PLUGIN_VAULT_HOSTS: hosts is a list: set it in the configuration file`.
  - Two settings with one variable fail the start, set or not, naming both: `SAURON_PLUGIN_VAULT_AUTH_TOKEN names plugin "vault" attribute auth.token and plugin "vault_auth" attribute token`. A set one is not used, its value is not added to the mask, and neither setting is then also reported as required. When more than two settings share the variable, the line names each of them. Two settings of one plugin's schema that read one variable break the SDK's rules, so that plugin fails the launch, in every command, `show vocabulary` and `export vocabulary` included, and this line names settings of different plugins only.
  - A set `SAURON_PLUGIN_*` variable that names no setting of a declared plugin fails the start, naming the variable and never its value (`SAURON_PLUGIN_GONE_TOKEN: names no setting of a configured plugin`), so a stale variable of a removed plugin fails `run` and `check` until it is unset.
  - A plugin process gets none of Sauron's environment: a value reaches it only as a setting, through `Configure`.
- **Sensitive** settings come only from their variable: the configuration is one map, so one is refused from the file and `--set` alike. Every sensitive value met, one refused because it is in the configuration included, is added to the command's mask before any diagnostic is printed and before any plugin is configured (see [What is masked](@/reference/telemetry.md#what-is-masked)). The value of a variable two settings share is not added: it is used by neither.
- `--set plugins.<name>.settings.<key>=<value>` works.

### What the check says {#what-the-check-says}

Sauron checks the settings an operator gave it against the schema before it sends them.

- **What each command does:** `run` and `check` launch every declared plugin, read its sentences and its schema, and check its settings, once all have launched; `run` then configures each one with its resolved settings, before any scenario, so a plugin that refuses its settings fails the run at once. `show vocabulary` and `export vocabulary` only launch them and read their sentences: they check no setting, read no `SAURON_PLUGIN_*` variable and add nothing to the mask.
- **The check:** every failure is reported, and the start fails (`start: …`) before any feature file is read. The variables' failures come first (a variable two settings share, a variable that names no setting), each a line of its own with no plugin prefix; then the settings' failures, by plugin and by dotted path, each as `plugin "<p>": settings: <diagnostic>`. A diagnostic names paths, types and variables, never a value, since a secret under a mistyped key must not be printed:
  - a key the schema does not declare, at any depth: `auth.tokn: unknown attribute`;
  - a value of another type, or text that does not parse to it: `retries: expected a number, got a string`; each item of a list must be a string (`hosts[1]: expected a string, got a number`; an empty item, `hosts: [a, ~]`, is `hosts[1]: expected a string, got no value`). A key with no value (`token:`) is dropped by the configuration's loader before the check, so it is no diagnostic: it reads as absent, and fails only as `is required`;
  - a sensitive setting in the configuration: `auth.token: is sensitive: set SAURON_PLUGIN_VAULT_AUTH_TOKEN`;
  - a required setting absent once the variables are applied: `auth.url: is required`. Required means present: an empty string or list passes. A required setting is checked only when the object holding it is present: the settings themselves always are, and so is a required object, whose members are checked whether any is set or not and which the plugin receives empty when none is (the configuration cannot hold an empty object: `auth: {}` reads as no `auth`). `check` configures no plugin, so there a required sensitive setting may be absent, a required object's included; every other check is the same.

## types {#types}

The custom placeholder types, by name, which plugins' sentences use as `{<name>}` ([Custom placeholders](@/reference/language.md#custom-placeholders)). Each is a subset of JSON Schema for one simple type:

```yaml
apiVersion: sauron.raitonbl.github.io/v1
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

- **Names:** a lowercase identifier (`[a-z][a-z0-9_]*`) that is no built-in placeholder or block (`string`, `table`, …). Like every key, a name is read in lower case, so `Environment` defines `environment`; a name that is not an identifier once lower-cased (`my-env`), or that then shadows a built-in (`String`), is an error. A type declared with no definition (`name:` or `name: {}`) is an error: `type "<name>" has no definition`.
- **`type`** (required) is `string`, `integer`, `number` or `boolean`; `object`, `array` and anything else are errors.
- **Keywords:**
  - `format`, `enum`, `description` and `examples` apply to any type;
  - `pattern`, `minLength` and `maxLength` to a string only;
  - `minimum`, `maximum`, `exclusiveMinimum` and `exclusiveMaximum` to an integer or a number only.

  Another keyword, or one that does not apply to the type, is an error.
- **Their values,** in the file: text for `type`, `pattern`, `format` and `description`; a list for `enum` and `examples`; a number for the bounds; an integer for the lengths ([Types of values](@/concepts/configuration.md#types-of-values)).
- **What is checked:**
  - `pattern` is Go RE2, unanchored, and must compile; lengths count characters; `format` is an annotation and is never checked;
  - lengths must not be negative, and bounds must be finite; bounds or lengths that leave no value (no integer, for `integer`) are an error (`exclusiveMinimum 3 and exclusiveMaximum 3 leave no value`);
  - `enum` must not be empty; each value must be of the type, not an empty string, and meet the type's other keywords; each of `examples` must be a value the type takes.
- **Numbers** are compared exactly, but the bounds are 64-bit floats, so a bound beyond 2^53 is rounded.
- A project's index may define types of its own, which apply only to its parameters ([The index file](#index-file)).
- `--set types.<name>.<keyword>=<value>` works (`--set types.environment.enum=dev,prod`). Text given to `--set types.x.enum` stays text, so an integer type refuses it as not an integer.

## http {#http}

How Sauron reaches the network. TLS and proxy apply to every request the application makes through its one HTTP client; the rest is for the built-in file steps.

```yaml
apiVersion: sauron.raitonbl.github.io/v1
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
  - The `security.type` and the fields it requires: `basic` (`username`, `password`), `bearer` (`token`), `header` (`header`, `value`), `repository` (the repository's token sent as `Authorization: Bearer`; the repository must be GitLab or GitHub; GitHub Packages refuse a fine-grained token: [Permissions](@/reference/permissions.md#registries)) and `netrc` (the login and password of the server's host, from `$NETRC` or else `~/.netrc`, read once when the run starts: a missing file or machine fails the start), and `maven` (`server`, the `<id>` of a `<server>` in `$MAVEN_SETTINGS` or else `~/.m2/settings.xml`, read once when the run starts, `${env.X}` expanded; a missing file or server, an unset variable or an encrypted `{…}` password fails the start, and the load requires `server`). The load checks the type, the repository and the `header` name; the secrets (`username`, `password`, `token`, `value`) are credentials, required only by `run` (see [What a command needs](@/concepts/configuration.md#what-a-command-needs)).
  - A URL with `user:pass@` is refused, here and in a step. Errors name the server, never the secret.
  - The credential is set on the request, so a redirect to another domain drops it.
  - A server must be declared in the file before the environment can fill its secret: `SAURON_HTTP_SERVERS_<NAME>_SECURITY_TOKEN` sets the `token` of a declared server, written or not; it does not create the server.
- **Step headers:** `with the headers {table}` adds columns `header | value` to a download. `Authorization`, `Proxy-Authorization`, `Cookie` and any header the matched server's security sets are refused: credentials belong to `servers`.
- Plugins do not get this transport: each runs in its own process, with its own network and whatever its `settings` give it. Nothing under `http` or `archive` reaches a plugin or the template data's configuration, but for each server's `url`, which a dynamic value reads as `.HTTP.Servers.<name>.URL` ([Dynamic values](@/reference/language.md#dynamic-values-in-a-step)); a server's `security` is never reachable.

## archive {#archive}

What an archive may expand to, checked on the bytes actually read, never on the sizes the archive declares. The limits are `max_extracted_size` and `max_entries`. A `max_extracted_size` or `max_entries` of 0 or less means no limit. One sentence draws on one `max_extracted_size` budget across every pass it makes over the archive, a compressed stream's decompressed bytes included, whether a sentence reads them or not. The check pass, made once per archive and scenario, counts toward every sentence that reuses it; a tar's pax global headers count toward `max_entries` like any other entry. They alone bound an entry `is extracted as` a file. `max_saved_entry_size` bounds only an entry `is saved as` a value, which the State holds; over it the step fails naming the key. Text checks on files and entries (`should contain`, `should not contain`, `should match`, `should not match`) stream and have no size limit of their own: what they read of an entry is still bounded by `max_extracted_size`, and a positive check stops at the first find; `http.download.max_size` bounds downloads only. Decoder memory does not depend on these limits: a zstd frame declaring a window over 128MiB, or an xz stream a dictionary over 64MiB, is refused before its decoder allocates it, with an error naming that cap; every window the zstd and xz CLIs write by default, `xz -9` and `zstd -19` included, fits ([Architecture](@/concepts/architecture/sauron-cli/executing-a-step.md) has the bounds). An entry with `..`, an absolute path, a symbolic or hard link, a device or a named pipe is refused. The format is detected by the file's bytes, never its extension, but for brotli, which has no magic number: zip (and so jar, war, ear, apk and the rest of the zip family, also behind a prefix, as an executable jar or a self-extracting zip is), and tar (v7, ustar, pax and GNU; an all-zero first block is an empty tar), plain or compressed with gzip, zstd, xz, bzip2, lz4, snappy, MinLZ or brotli (tar.gz or tgz, tar.zst, tar.xz, tar.bz2, tar.br…). Brotli is recognised from its first bytes when they inflate to at least 1KiB; otherwise, as an incompressible content's do not, only a file named `*.br` is taken for brotli, once its first 64KiB inflate without a decoding error. A compressed file that holds no tar is one entry, named by the gzip header, else by the file's name without the compression's extension (`.gz`, `.zst`…). A file of none of them is refused with the formats tried (`not a supported archive (zip, tar, gz, zst, xz, bz2, lz4, sz, mz, br)`). A zip inside a compressed stream is not read.

## registries {#registries}

Where the package and image sentences look. It holds no secret, so it is in the configuration's public view. Sauron reads a registry's credentials from the configuration or from the host's tool files itself, and runs no package client for any registry ({{ <ref id="ADR-0019" /> }}).

```yaml
apiVersion: sauron.raitonbl.github.io/v1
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

- **`pull_wait`** (`0` checks once) is how long `should exist` and `is downloaded as` wait while the registry answers "not found" or fails in a way another attempt may not meet (a 5xx or 429, a connection that cannot be made or is reset); the scenario's timeout still wins. Any other error (a 401, say) fails at once.
- **`max_attempts`** (at least 1) and **`backoff`** of `maven`, `npm` and `container` shape a registry's retries like `http.download`. The toolkit applies them.
- **`maven.server`** and **`npm.server`** name an `http.servers` entry, which must be declared; its URL is the repository and its credentials apply.
  - Maven with none is Maven Central, unless `settings.xml` has a `<mirror>` whose `mirrorOf` lists `*` or `central` (and not `!central`): that mirror replaces Central, and the credentials of its `<server>` apply.
  - npm with none reads the host's client configuration, chosen by **`npm.client`**: `auto`, `npm`, `pnpm` or `yarn`, anything else fails the load. Sauron never runs the client ({{ <ref id="ADR-0019" /> }}).
    - `npm` reads `~/.npmrc` (`NPM_CONFIG_USERCONFIG`; `NPM_CONFIG_REGISTRY` beats the file's `registry=`, never a scope's). `pnpm` reads that and then pnpm's global `rc` (`$XDG_CONFIG_HOME/pnpm/rc`, else `~/.config/pnpm/rc`; `~/Library/Preferences/pnpm/rc` on macOS). `yarn` reads `~/.yarnrc.yml` (`npmRegistryServer`, `npmScopes`, `npmRegistries`; `YARN_NPM_REGISTRY_SERVER`, `YARN_NPM_AUTH_TOKEN`), `~/.yarnrc` (`registry`; `YARN_REGISTRY`) and `.npmrc`. `auto` reads every file that exists, in the order `.npmrc`, pnpm `rc`, `.yarnrc.yml`, `.yarnrc`.
    - The registry is the `@scope:registry=` (Yarn: `npmScopes.<scope>.npmRegistryServer`), then `registry=`, else `registry.npmjs.org`. The credentials are the registry's `//host/path/:_authToken`, `_auth`, or `username` with `_password` (Yarn: `npmAuthToken`, `npmAuthIdent`), and `${ENV}` is expanded when the value is used (an unset variable is an error).
    - With several files, the first that sets a scope's registry, the default registry or a host's credential wins, each on its own. A debug log names the file that gave the registry (never the secret).
- **`container.provider`** is the CLI containers run with, `docker` or `podman`; any other value fails the load. **`platform`** is the os/arch whose image config the labels are read from.
- **Image credentials** are the host's: Docker's `config.json` and credential helpers, Podman's `auth.json`. `http.tls` and `http.proxy` apply; `http.servers` does not. What each registry's login needs: [Permissions](@/reference/permissions.md#registries).
- **Maven passwords** that are encrypted (`{…}`) are refused with an error saying so; Maven profiles are not read.

## execution.commands {#execution-commands}

The programs and containers a scenario runs.
- `environment` lists the host's variables a local run receives beside `PATH`, `HOME`, `TMPDIR`, `LANG` and `LC_ALL` (`JAVA_HOME` is how `jar` finds a JDK). A name must be an identifier, and one that starts with `SAURON_` (the binary's prefix) is refused at load; it is never passed, even listed.
- `max_output` caps each output stream of a run; a run that writes more fails instead of being truncated.

## home {#home}

Sauron's home is the one directory that holds its projects, its executions and its plugins. It is not a key of the file: `SAURON_HOME` sets it, `~/.sauron` when unset, and a leading `~` is expanded.
- The path must then be absolute, or the start fails with `SAURON_HOME "<value>": not an absolute path or one under ~/`.
- `<home>/projects/` holds every [project](@/concepts/projects.md), `<home>/executions/` the web app's executions with their reports, and `<home>/plugin/` the plugins' files.
- `<home>/configuration.yaml`, else `<home>/configuration.json`, is the configuration file when `--config` is not given; with both, the YAML one is read. Unlike a project's index and values files, which must not exist as both, both here is not an error.
- The web app shows it, read-only, on its configuration page.

## The project's files {#project-files}

A [project](@/concepts/projects.md) describes itself in files directly inside its folder: the index, the values file and its preset files. The web app finds a local project by its index; `run` and `check` read the index when it is there, and a project with none has parameters that are strings with no default. The values file and the preset files are optional. None is part of the configuration. Each is `.yaml` or `.json`, never both, and takes the header of the configuration file, with `apiVersion: sauron.raitonbl.github.io/v1`, its own `kind` and every setting under `spec`.

### The index file {#index-file}

`index.yaml` or `index.json`, of `kind: Project`. Its JSON Schema is [project.schema.json](../../api/project/v1/project.schema.json). Under `spec` it holds, all optional:

- `name`, `description` and `tags`: what the web app shows for the project. A local project's name is its folder's name, and its description and tags are read live from the index.
- `parameters`: the [parameters](@/concepts/configuration.md#parameters) the scenarios read (see [Parameters](#parameters)).
- `types`: custom placeholder types of this project, with the keywords of [`types`](#types). They apply only to this project's parameters: a project's type wins over a configuration type of the same name there, and a name that is a built-in placeholder is refused. No sentence sees them.

```yaml
apiVersion: sauron.raitonbl.github.io/v1
kind: Project
spec:
  description: Smoke scenarios of the release pipeline.
  tags: [smoke]
  types:
    channel:
      type: string
      enum: [stable, beta]
  parameters:
    environment:
      $ref: environment       # a type of the project's or of the configuration's types
      default: dev
      description: Where the release is deployed.
    version:
      type: string
      pattern: ^[0-9]+\.[0-9]+\.[0-9]+$
    retries:
      type: integer
      minimum: 0
      default: 3
```

### Parameters {#parameters}

{% raw %}
Each entry of `parameters` gives the type, the default and the description of a parameter its scenarios read as `{{ .Parameters.<name> }}`.
{% endraw %}

- **A name** is letters, digits and underscores, not starting with a digit.
- **A parameter** is either `$ref: <type>`, a type of the project's `types` or of the configuration's [`types`](#types), with only `default` and `description` beside it; or a type written in place, with `type` and the keywords of [`types`](#types), under the same rules, and `default`.
- **`default`** is a value of the type, and the value a run takes when it is given none. `description` is text.
- **A parameter the index does not declare,** or every parameter when there is no index, is a string with no default.
- **A value** a run takes is the one given, else the scenario's [preset](#preset-files)'s, else the values file's (a Git project's value set in the web app first), else the default. It is checked against its parameter's type, and every failure names the parameter: `parameters.<name>: needs a value`, `not an integer`, `not a number`, `not a boolean`, `not one of …`, `does not match …`, `shorter than …`, `longer than …`, `less than …`, `greater than …`, `not greater than …` (an `exclusiveMinimum`) or `not less than …` (an `exclusiveMaximum`). When and where it is checked: [`sauron run`](@/reference/commands.md#sauron-run) and [Starting an execution](@/concepts/web-app.md#starting-an-execution); the web app checks it in the page too, save `pattern`, which only the server checks.
- **A number** in a message, a default or an example is written in plain decimal, never with an exponent: `greater than 1000000`, `less than 0.00001`.

### The values file {#values-file}

`values.yaml` or `values.json`, of `kind: Values`. Its JSON Schema is [values.schema.json](../../api/project/v1/values.schema.json). `spec` maps a parameter's name to a string, a number or a boolean: non-secret values shared by every execution of the project, which prefill a new execution. A value changed for one execution is never written back; the project's [Parameters tab](@/concepts/web-app.md#projects) sets and removes shared values. For a Git project, a value set there wins over the repository's values file and lives outside it. A secret never goes in it: the web app shows the file's text with secret values masked.

```yaml
apiVersion: sauron.raitonbl.github.io/v1
kind: Values
spec:
  environment: staging
  retries: 5
```

### Preset files {#preset-files}

`<name>.preset.yaml` or `<name>.preset.json`, of `kind: Preset`, directly inside the project's folder. Its JSON Schema is [preset.schema.json](../../api/project/v1/preset.schema.json). `<name>` holds lowercase letters, digits, underscores and dashes, and does not start with a dash. `spec` maps a parameter's name to a string, a number or a boolean, as the values file does: the values of the scenarios tagged `@sauron_preset_<name>` (see [Units of test](@/concepts/units-of-test.md#presets)). A preset may set a parameter the index does not declare, which is then a string. A preset file no scenario names is fine. The web app's [Presets tab](@/concepts/web-app.md#projects) and the [AI tools](@/concepts/ai-agents.md#the-tools) create, change, rename and remove them, in a Git project's clone too, where a fetch discards them.

```yaml
apiVersion: sauron.raitonbl.github.io/v1
kind: Preset
spec:
  environment: staging
  retries: 1
```

{% raw %}
**A preset's value may be filled when the project is read.** It may hold a [dynamic value](@/reference/language.md#dynamic-values) that names only what is known before any run: the public configuration (`.Configuration`, or `.Config`), the URL of an `http.servers` entry (`.HTTP.Servers.<name>.URL`) and the date (`.Date`): the execution's date, taken when it is created, which its steps see too ([the language](@/reference/language.md#dynamic-values-in-a-step)), else, when no execution is created (`check`, the Presets tab), the day the project is read. It is filled once, when `check`, `run`, the web app or an AI tool reads the project, and the filled value is the one checked against the parameter's type, run with, and kept in the execution's history and its report; a server's `security` is never reachable. A field only a run knows (`.Git`, `.MergeRequest`, `.Workflow`, `.Values`, `.Files`, `.Parameters`, and `.Repository` and `.Engine`, which a preset reads from `.Configuration`) is an `INVALID-PRESET` problem of the preset file that names the parameter and the field: `parameter "repo": runtime: dynamic value "{{ .Git.Branch }}": .Git.Branch is known only to a run: a preset names only .Configuration, .HTTP.Servers and .Date`. The [Presets tab](@/concepts/web-app.md#projects) shows each value as the file holds it and what it is filled to.

```yaml
apiVersion: sauron.raitonbl.github.io/v1
kind: Preset
spec:
  repository_url: "{{ .HTTP.Servers.nexus.URL }}/repository/releases"
```
{% endraw %}

A scenario with a preset reads, for each parameter, the value given to the run (`run --set`, or the execution's request), else its preset's, else the values file's, else the default; a scenario with none reads the run-wide preset's in its place when the run names one (`run --preset`, or the request's `preset`), and the values file's and the default as before. Each scenario's values are checked against the parameter's type before the run starts, and a refused value of a preset's scenarios names the preset: `parameters.retries: preset "staging": not an integer`.

**What validation reports.** `check`, `run` and the web app always check the index, the values file and the preset files, and list them with the project's feature files whenever they exist, with no scenarios. Their problems are problems with no line ([`sauron check`](@/reference/commands.md#sauron-check)): `SYNTAX` when a file is neither YAML nor JSON, or holds `more than one JSON value`, else one `INVALID-INDEX` per error of the index, one `INVALID-VALUES` per error of the values file and one `INVALID-PRESET` per error of a preset file, each of the last two including a value its parameter's type refuses:

- the header: `apiVersion "<got>" is not sauron.raitonbl.github.io/v1`, `kind "<got>" is not Project` (or `Values`, or `Preset`), `<key> is not apiVersion, kind or spec: every setting goes under spec`, `spec is not a mapping`, `<key> has no value`;
- a parameter, each prefixed `parameter "<name>": `: `has no definition: a mapping of keywords`, `a name holds letters, digits and underscores only, not starting with a digit`, `$ref takes only default and description beside it, not <key>`, `$ref <value> is not a type's name`, `$ref "<type>" names no type of the project's or the configuration's types`, `description <value> is not a text`, `default: <value>: <reason>`, and the errors of [`types`](#types), one problem each;
- the file: `index.yaml and index.json both exist: keep one` (and the same for the values file and a preset's files), `a preset's name holds lowercase letters, digits, underscores and dashes only, not starting with a dash`, `not a regular file`, `cannot be opened inside the project`, `the file is larger than 1 MiB`.

## What's next

- [What is masked](@/reference/telemetry.md#what-is-masked), for the credentials of the configuration in the logs and the traces
- [Settings schema](@/reference/plugin-contract.md#settings-schema), for the settings a plugin declares
- [Run a project](@/tasks/run-a-project.md), for how a project and its groups use the run's concurrency
