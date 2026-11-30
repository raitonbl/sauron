+++
title = "Configuration reference"
description = "The file you write, the variables and flags that override it, where each credential goes, how servers, registries and plugins are declared, and what a wrong value does."
weight = 4

[extra]
kind = "narrative"
audience = ["operator"]
level = "reference"
+++

The configuration says where and how your scenarios run, so that no scenario holds an address, a credential or a timeout ({{ <ref id="ADR-0003" /> }}). You write it once for your repository, your engines and your plugins.

{% <devlab.callout type="tip" title="Takeaways"> %}
- Every setting goes under `spec`, in a file that opens with `apiVersion` and `kind`. Values are decoded strictly, so a typo or a wrong type fails the load by its path ({{ <ref id="ADR-0021" /> }}).
- A value comes from the file, from a `SAURON_` variable or from `--set`. Prefer variables for credentials; only `run` needs them.
- Registries and their credentials come from a server you declare or from your host's own tool files, which Sauron reads itself: it runs no package client ({{ <ref id="ADR-0025" /> }}). Each plugin is declared by name.
{% </devlab.callout> %}

## What you need

A project on GitLab or GitHub and, for `sauron run` and the web app `sauron` starts, a token for it. `validate`, `show vocabulary` and `export vocabulary` need no token.

The engine is the one `--engine` names, else the one marked `default: true`, else the only engine configured. With none of these, `run` and `validate` fail (`config: invalid: engine: argo, gitlab-ci are configured and none is default: pass --engine or mark one default: true`, for two engines), and `show vocabulary` and `export vocabulary` fail with `vocabulary: the vocabulary depends on the engine; set --engine`.

## Configuration {#configuration}

{% raw %}
The operator writes the configuration file.

**The file** opens with a header, and every setting goes under `spec`:

```yaml
apiVersion: sauron.raitonbl.github.io/v1alpha1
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

- A missing or other `apiVersion` or `kind` is an error naming the expected value (`config: invalid: <file>: apiVersion "<got>" is not sauron.raitonbl.github.io/v1alpha1`, `… kind "<got>" is not Configuration`).
- A top-level key other than `apiVersion`, `kind` and `spec` is an error (`… <key> is not apiVersion, kind or spec: every setting goes under spec`); `spec` must be a mapping. A header with no `spec` gives the defaults.
- The header and the `spec` level exist only in the file. Every key path on this page (`execution.scenario_timeout`, `types.<name>`) is relative to `spec`, and is the path the environment and `--set` use.

**Sources**
- `--config` names a file, and `--set key=value` overrides single keys, with no `spec.` prefix (`--set execution.scenario_timeout=45m`); the `--repository-*` flags win over `--set`.
- Environment variables use the `SAURON_` prefix: the binary's name in upper case (`SAURON_EXECUTION_SCENARIO_TIMEOUT`). They override only keys the file or the defaults already have, so they cannot declare a custom type or a plugin by themselves; `--set` can.
- `run`, `validate`, `show vocabulary`, `export vocabulary` and `sauron` itself each load the configuration once, in the command, before anything else starts; `version` loads none. A bad `--config`, override or value is one error line on the standard error, with no event log of the application's graph.
- An unknown key, in the file or from `--set`, is an error naming its path (`config: invalid: unknown keys execution.timeout, http.servers[nexus].security.realm`). An engine's and a custom type's unknown keys have their own errors (`engine "<name>": unknown keys …`, `type "<name>": unknown keywords …`), a plugin's `settings` are checked against the plugin's schema when the plugins start (see [`plugins`](@/use/configuration.md#configuration)), and `parameters` has its own error (`parameters belong to a run: give them with --parameter or SAURON_PARAMETER_<NAME>`). A variable naming no key is never read, so the environment sets only known keys; the plugins' own `SAURON_PLUGIN_<NAME>_<PATH>` variables are the exception, read and checked as [`plugins`](@/use/configuration.md#configuration) says.

**Requirements per command:** loading checks only the structure (the header, the types of values, the kinds, `$ref`, the proxy and server URLs, the engine selection, the custom types, the plugin declarations, the `http` servers and `ca_file`, the registries, the size and poll limits and `execution.commands.environment`). What a command needs beyond it, it declares, and only that is checked.
- `run` and `sauron` declare the credentials: the repository's token and the `http.servers` secrets ([`http`](@/use/configuration.md#configuration)). Without the token it fails with `config: invalid: repository: a token is required: set repository.token, --repository-token or the SAURON_REPOSITORY_TOKEN environment variable`. An engine's token stays optional.
- `validate`, `show vocabulary` and `export vocabulary` declare none: a repository with no token loads and runs.

**Types of values:** a value in the file must have the YAML/JSON type its key declares; nothing is converted.
- Refused: a scalar for a list (`enum: dev`), text for a number or a boolean (`max_entries: "2"`, `enabled: "false"`), a number or a boolean for text (`url: 7`, `pattern: true`), a fraction for an integer (`max_entries: 2.5`), a mapping for a list, a list for a mapping (`types: [a]`), a duration written as a number (`scenario_timeout: 20`), and a key with no value (`token:`), except inside a plugin's `settings`, where such a key is dropped without a word and reads as absent. A plugin's `settings` follow its schema instead (see [`plugins`](@/use/configuration.md#configuration)): text is parsed to the declared type there, from every source.
- The error is the decoder's, naming the key path and the expected type: `config: invalid: <file>: decode: … 'types[x].pattern' expected type 'string', got unconvertible type 'int'`, `'archive.max_entries' 2.5 is not an integer`.
- Environment variables and `--set` are text by nature and are parsed to the key's type (a number, a boolean, a duration, a list split on commas). Text that does not parse is an error naming the key and the type: `'archive.max_entries' cannot parse value as 'int'`.

**`repository`:** exactly one, with `kind` (`gitlab` or `github`), `url` and `token`; only `run` requires the token ([Requirements per command](@/use/configuration.md#configuration)).
- Overridden by `--repository-{kind,url,token}` and `SAURON_REPOSITORY_*`.
- GitLab with no `url` is gitlab.com.
- GitHub with no `url`, `github.com` or `api.github.com` is the public service; any other url is GitHub Enterprise.
- The `url` carries no credentials, from whichever source: one with a user or a password fails the load (`config: invalid: repository.url: holds credentials: set repository.token`), and one that does not parse too (`repository.url: not a URL`). Neither message quotes the URL, since the load fails before anything masks it. Its scheme and host are not checked.

**`engines`:** named. Each engine is either:
- `$ref: repository`, the repository's own CI; or
- `kind: argo-workflows`, with a required `url`, `namespace` and `refParameter` (the template parameter that receives the branch or commit SHA), and an optional `token`. The `url` carries no credentials, as the repository's (`engine "<name>": url: holds credentials: set token`, `engine "<name>": url: not a URL`, the URL never quoted); its scheme and host are not checked.

**Which engine runs:** the scenarios of a command run on one engine.
- Any engine may say `default: true` (false when absent); at most one may.
- The engine is the one `--engine <name>` names (it must be configured), else the one marked `default: true`, else the only engine configured.
- With none of these, the command fails: see [What you need](@/use/configuration.md#what-you-need).

**`execution`**
- There is no `concurrency` key: the scenarios that run at once are the run's own, `run --concurrency` or the maximum concurrency of an execution made in the web app, 1 by default and at most the machine's logical CPUs (see [Commands and flags](@/use/commands.md#commands-and-flags)). A key `concurrency` under `execution`, or under an engine, is an unknown key and fails the load (`config: invalid: engine "argo": unknown keys concurrency`).
- `logs.max_size` (default 64MiB): the most one job log file may hold; a log over it fails the step with `job <name> log: more than execution.logs.max_size (<n> bytes)`.
- `poll.initial` and `poll.max` (default 1s and 5s): how often a waiting step probes. The first probe is immediate, the interval doubles up to `max`. It drives the expectation waits and the `pull_wait` waits.
- `scenario_timeout`: how long a scenario may take (default 30m).
- `post_execution_cleanup.enabled` (default true): whether the merge requests a scenario opened are closed once it has run; one it names with `the merge request {int} is open` is never closed. The rest of the cleanup always happens, passed or failed, timed out or interrupted: the new branches are deleted, and unfinished pipelines, workflow runs and Argo workflows are cancelled or stopped. A commit on an existing branch is never undone.

**Parameters:** a run's own values, which scenarios read as `{{ .Parameters.<name> }}`.
- Given with the repeatable `--parameter name=value`, or `SAURON_PARAMETER_<NAME>` (the name arrives in lower case); the flag wins.
- A name is letters, digits and underscores. They are never in the configuration file: a `parameters` key, under `spec` or from `--set`, is rejected.

**`log.level`:** default `info`; env `SAURON_LOG_LEVEL`.

**`home`:** Sauron's own directory; default `~/.sauron`; env `SAURON_HOME` (the binary's name, upper case, then `_HOME`). A leading `~` is expanded.

**`plugins`:** every plugin must be declared, by name:

```yaml
apiVersion: sauron.raitonbl.github.io/v1alpha1
kind: Configuration
spec:
  plugins:
    vault:
      file: vault.plugin   # absolute, or relative to <home>/plugin/
      settings:            # optional; checked against the plugin's schema
        url: https://vault.local
        retries: 3
        hosts: [a.local, b.local]
```

- `file` is required. It must exist and be executable, or every command that launches the plugins fails, naming the plugin.
- Keys are read in lower case, so plugin names and setting keys reach the plugin in lower case (`authToken` arrives as `authtoken`).
- **The schema:** each plugin declares the settings it takes, with their types (string, number, bool, list of strings, object), which are required and which are sensitive (the SDK's [Settings schema](@/use/extend/plugin-contract.md#settings-schema)). A plugin whose schema breaks the SDK's rules fails the launch, naming the plugin (`plugin "<p>": plugin: capabilities: schema: attribute "<path>": <reason>`), in every command.
- **What each command does:** `run` and `validate` launch every declared plugin, read its sentences and its schema, and check its settings, once all have launched; `run` then configures each one with its resolved settings, before any scenario, so a plugin that refuses its settings fails the run at once. `show vocabulary` and `export vocabulary` only launch them and read their sentences: they check no setting, read no `SAURON_PLUGIN_*` variable and add nothing to the mask.
- **The check:** every failure is reported, and the start fails (`start: …`) before any feature file is read. The variables' failures come first (a variable two settings share, a variable that names no setting), each a line of its own with no plugin prefix; then the settings' failures, by plugin and by dotted path, each as `plugin "<p>": settings: <diagnostic>`. A diagnostic names paths, types and variables, never a value, since a secret under a mistyped key must not be printed:
  - a key the schema does not declare, at any depth: `auth.tokn: unknown attribute`;
  - a value of another type, or text that does not parse to it: `retries: expected a number, got a string`; each item of a list must be a string (`hosts[1]: expected a string, got a number`; an empty item, `hosts: [a, ~]`, is `hosts[1]: expected a string, got no value`). A key with no value (`token:`) is dropped by the configuration's loader before the check, so it is no diagnostic: it reads as absent, and fails only as `is required`;
  - a sensitive setting in the configuration: `auth.token: is sensitive: set SAURON_PLUGIN_VAULT_AUTH_TOKEN`;
  - a required setting absent once the variables are applied: `auth.url: is required`. Required means present: an empty string or list passes. A required setting is checked only when the object holding it is present: the settings themselves always are, and so is a required object, whose members are checked whether any is set or not and which the plugin receives empty when none is (the configuration cannot hold an empty object: `auth: {}` reads as no `auth`). `validate` configures no plugin, so there a required sensitive setting may be absent, a required object's included; every other check is the same.
- **Types:** text is parsed to the declared type, whatever its source. A number is any YAML number, or text written as one (`3`, `-2.5`, `1e3`); a bool is a YAML bool, or the text `1`, `t`, `T`, `true`, `True`, `TRUE`, or `0`, `f`, `F`, `false`, `False`, `FALSE`. So `--set plugins.vault.settings.retries=3` and `retries: "3"` in the file are both the number 3. A list or an object is never parsed from text. The plugin receives a number as a float64; an absent optional setting stays absent, and nothing has a default.
- **Variables:** a string, number or bool setting may be set by `SAURON_PLUGIN_<NAME>_<PATH>`, the plugin's name and the setting's dotted path in upper case with every character outside `A-Z0-9` read as `_` (`vault`'s `auth.token` is `SAURON_PLUGIN_VAULT_AUTH_TOKEN`). It wins over the configuration, whether the file has the key or not, and creates the objects above it.
  - Text that does not parse: `plugin "vault": settings: SAURON_PLUGIN_VAULT_RETRIES: not a number` (or `not a bool`).
  - A list is set only in the configuration: `plugin "vault": settings: SAURON_PLUGIN_VAULT_HOSTS: hosts is a list: set it in the configuration file`.
  - Two settings with one variable fail the start, set or not, naming both: `SAURON_PLUGIN_VAULT_AUTH_TOKEN names plugin "vault" attribute auth.token and plugin "vault_auth" attribute token`. A set one is not used, its value is not added to the mask, and neither setting is then also reported as required. When more than two settings share the variable, the line names each of them. Two settings of one plugin's schema that read one variable break the SDK's rules, so that plugin fails the launch, in every command, `show vocabulary` and `export vocabulary` included, and this line names settings of different plugins only.
  - A set `SAURON_PLUGIN_*` variable that names no setting of a declared plugin fails the start, naming the variable and never its value (`SAURON_PLUGIN_GONE_TOKEN: names no setting of a configured plugin`), so a stale variable of a removed plugin fails `run` and `validate` until it is unset.
  - A plugin process gets none of Sauron's environment: a value reaches it only as a setting, through `Configure`.
- **Sensitive** settings come only from their variable: the configuration is one map, so one is refused from the file and `--set` alike. Every sensitive value met, one refused because it is in the configuration included, is added to the command's mask before any diagnostic is printed and before any plugin is configured (see [Telemetry](@/use/report-and-telemetry.md#telemetry)). The value of a variable two settings share is not added: it is used by neither.
- `--set plugins.<name>.settings.<key>=<value>` works.

**`types`:** the custom placeholder types, by name, which plugins' sentences use as `{<name>}` ([Custom placeholders](@/use/writing-scenarios.md#custom-placeholders)). Each is a subset of JSON Schema for one simple type:

```yaml
apiVersion: sauron.raitonbl.github.io/v1alpha1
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
- **Their values,** in the file: text for `type`, `pattern`, `format` and `description`; a list for `enum` and `examples`; a number for the bounds; an integer for the lengths ([Types of values](@/use/configuration.md#configuration)).
- **What is checked:**
  - `pattern` is Go RE2, unanchored, and must compile; lengths count characters; `format` is an annotation and is never checked;
  - lengths must not be negative, and bounds must be finite; bounds or lengths that leave no value (no integer, for `integer`) are an error (`exclusiveMinimum 3 and exclusiveMaximum 3 leave no value`);
  - `enum` must not be empty; each value must be of the type, not an empty string, and meet the type's other keywords; each of `examples` must be a value the type takes.
- **Numbers** are compared exactly, but the bounds are 64-bit floats, so a bound beyond 2^53 is rounded.
- `--set types.<name>.<keyword>=<value>` works (`--set types.environment.enum=dev,prod`). Text given to `--set types.x.enum` stays text, so an integer type refuses it as not an integer.

**`http`:** how Sauron reaches the network. TLS and proxy apply to every request the application makes through its one HTTP client; the rest is for the built-in file steps.

```yaml
apiVersion: sauron.raitonbl.github.io/v1alpha1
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
  - The `security.type` and the fields it requires: `basic` (`username`, `password`), `bearer` (`token`), `header` (`header`, `value`), `repository` (the repository's token sent as `Authorization: Bearer`; the repository must be GitLab or GitHub) and `netrc` (the login and password of the server's host, from `$NETRC` or else `~/.netrc`, read once when the run starts: a missing file or machine fails the start), and `maven` (`server`, the `<id>` of a `<server>` in `$MAVEN_SETTINGS` or else `~/.m2/settings.xml`, read once when the run starts, `${env.X}` expanded; a missing file or server, an unset variable or an encrypted `{…}` password fails the start, and the load requires `server`). The load checks the type, the repository and the `header` name; the secrets (`username`, `password`, `token`, `value`) are credentials, required only by `run`, so `validate`, `show vocabulary` and `export vocabulary` need none.
  - A URL with `user:pass@` is refused, here and in a step. Errors name the server, never the secret.
  - The credential is set on the request, so a redirect to another domain drops it.
  - A server must be declared in the file before the environment can fill its secret: `SAURON_HTTP_SERVERS_<NAME>_SECURITY_TOKEN` sets the `token` of a declared server, written or not; it does not create the server.
- **Step headers:** `with the headers {table}` adds columns `header | value` to a download. `Authorization`, `Proxy-Authorization`, `Cookie` and any header the matched server's security sets are refused: credentials belong to `servers`.
- Plugins do not get this transport: each runs in its own process, with its own network and whatever its `settings` give it. Nothing under `http` or `archive` reaches a plugin or the template data's configuration.

**`archive`:** what an archive may expand to, checked on the bytes actually read, never on the sizes the archive declares. `max_extracted_size` (default 2GiB) and `max_entries` (default 100000). A `max_extracted_size` or `max_entries` of 0 or less means no limit. One sentence draws on one `max_extracted_size` budget across every pass it makes over the archive, a compressed stream's decompressed bytes included, whether a sentence reads them or not. The check pass, made once per archive and scenario, counts toward every sentence that reuses it; a tar's pax global headers count toward `max_entries` like any other entry. They alone bound an entry `is extracted as` a file. `max_saved_entry_size` (default 1MiB) bounds only an entry `is saved as` a value, which the State holds; over it the step fails naming the key. Text checks on files and entries (`should contain`, `should not contain`, `should match`, `should not match`) stream and have no size limit of their own: what they read of an entry is still bounded by `max_extracted_size`, and a positive check stops at the first find; `http.download.max_size` bounds downloads only. Decoder memory does not depend on these limits: a zstd frame declaring a window over 128MiB, or an xz stream a dictionary over 64MiB, is refused before its decoder allocates it, with an error naming that cap; every window the zstd and xz CLIs write by default, `xz -9` and `zstd -19` included, fits ([Architecture](@/architecture/containers/sauron-cli/executing-a-step.md) has the bounds). An entry with `..`, an absolute path, a symbolic or hard link, a device or a named pipe is refused. The format is detected by the file's bytes, never its extension, but for brotli, which has no magic number: zip (and so jar, war, ear, apk and the rest of the zip family, also behind a prefix, as an executable jar or a self-extracting zip is), and tar (v7, ustar, pax and GNU; an all-zero first block is an empty tar), plain or compressed with gzip, zstd, xz, bzip2, lz4, snappy, MinLZ or brotli (tar.gz or tgz, tar.zst, tar.xz, tar.bz2, tar.br…). Brotli is recognised from its first bytes when they inflate to at least 1KiB; otherwise, as an incompressible content's do not, only a file named `*.br` is taken for brotli, once its first 64KiB inflate without a decoding error. A compressed file that holds no tar is one entry, named by the gzip header, else by the file's name without the compression's extension (`.gz`, `.zst`…). A file of none of them is refused with the formats tried (`not a supported archive (zip, tar, gz, zst, xz, bz2, lz4, sz, mz, br)`). A zip inside a compressed stream is not read.

**`registries`:** where the package and image sentences look. It holds no secret, so it is in the configuration's public view.

```yaml
apiVersion: sauron.raitonbl.github.io/v1alpha1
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
- **`max_attempts`** (default 3, at least 1) and **`backoff`** (default `2s`) of `maven`, `npm` and `container` shape a registry's retries like `http.download`. The toolkit applies them.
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
{% endraw %}

## Related pages

The credentials of the configuration read `***` in the logs and the traces; see **What is masked** under [Telemetry](@/use/report-and-telemetry.md#telemetry). Sauron checks a plugin's settings against the schema the plugin declares, and a sensitive setting comes only from its SAURON_PLUGIN_ variable: see [Settings](@/use/extend/plugin-contract.md). The run's concurrency is not a setting: see [Books and groups](@/use/writing-scenarios.md#collections-and-groups) for how a book and its groups use it.
