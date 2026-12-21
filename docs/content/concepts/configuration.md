+++
title = "Configuration"
description = "What the configuration is for, where a value comes from and which source wins, how a value's type is checked, which engine runs, what each command needs, and a run's parameters."
weight = 40

[extra]
kind = "concept"
audience = ["operator"]
+++


The configuration says where and how your scenarios run, so that no scenario holds an address, a credential or a timeout ({{ <ref id="ADR-0002" /> }}). You write it once for your repository, your engines and your plugins.

## Sources and precedence {#sources-and-precedence}

- `--config` names a file, YAML or JSON. Without it, Sauron reads `configuration.yaml` in its [home](@/reference/configuration.md#home), else `configuration.json`; with both, the YAML file is read and the JSON one ignored. With neither, the defaults apply. `--config` always wins, and Sauron never writes either file. A file that exists but cannot be read or parsed fails the command as a bad `--config` does.
- `--set key=value` overrides single keys, with no `spec.` prefix (`--set execution.scenario_timeout=45m`); the `--repository-*` flags win over `--set`.
- Environment variables use the `SAURON_` prefix: the binary's name in upper case (`SAURON_EXECUTION_SCENARIO_TIMEOUT`). They override only keys the file or the defaults already have, so they cannot declare a custom type or a plugin by themselves; `--set` can. Prefer variables for credentials.
- `run`, `check`, `get vocabulary`, `mcp` and `serve` each load the configuration once, in the command, before anything else starts; `version` loads it only to find the server's port, and `export commands`, `export configuration`, `completion` and `help` load none. A bad `--config`, override or value is one error line on the standard error, with no event log of the application's graph, and the command exits with status 2, or 64 for a flag the command refuses (see [Exit status](@/reference/commands.md#exit-status)).
- An unknown key, in the file or from `--set` of a command that reads the configuration on its own, is an error naming its path (`config: invalid: unknown keys execution.timeout, http.servers[nexus].security.realm`). An engine's and a custom type's unknown keys have their own errors (`engine "<name>": unknown keys …`, `type "<name>": unknown keywords …`), a plugin's `settings` are checked against the plugin's schema when the plugins start (see [`plugins`](@/reference/configuration.md#plugins)), and `parameters` has its own error (`parameters belong to a run: give them to sauron run with --set <name>=<value>, or SAURON_PARAMETER_<NAME>`). A variable naming no key is never read, so the environment sets only known keys; the plugins' own `SAURON_PLUGIN_<NAME>_<PATH>` variables are the exception, read and checked as [`plugins`](@/reference/configuration.md#plugins) says.

## Types of values {#types-of-values}

A value in the file must have the YAML/JSON type its key declares; nothing is converted ({{ <ref id="ADR-0003" /> }}).

- Refused: a scalar for a list (`enum: dev`), text for a number or a boolean (`max_entries: "2"`, `enabled: "false"`), a number or a boolean for text (`url: 7`, `pattern: true`), a fraction for an integer (`max_entries: 2.5`), a mapping for a list, a list for a mapping (`types: [a]`), a duration written as a number (`scenario_timeout: 20`), and a key with no value (`token:`), except inside a plugin's `settings`, where such a key is dropped without a word and reads as absent. A plugin's `settings` follow its schema instead (see [`plugins`](@/reference/configuration.md#plugins)): text is parsed to the declared type there, from every source.
- The error is the decoder's, naming the key path and the expected type: `config: invalid: <file>: decode: … 'types[x].pattern' expected type 'string', got unconvertible type 'int'`, `'archive.max_entries' 2.5 is not an integer`.
- Environment variables and `--set` are text by nature and are parsed to the key's type (a number, a boolean, a duration, a list split on commas). Text that does not parse is an error naming the key and the type: `'archive.max_entries' cannot parse value as 'int'`.

## What a command needs {#what-a-command-needs}

A project on GitLab or GitHub and, for `sauron run`, the web app `sauron serve` starts and `sauron mcp`, a token for it ([Permissions](@/reference/permissions.md) lists what it must be allowed to do).

Each command that loads the configuration needs an engine: see [Which engine runs](@/concepts/configuration.md#which-engine-runs).

Loading checks only the structure (the header, the types of values, the kinds, `$ref`, the proxy and server URLs, the engine selection, the custom types, the plugin declarations, the `http` servers and `ca_file`, the registries, the size and poll limits and `execution.commands.environment`). What a command needs beyond it, it declares, and only that is checked.
- `run`, `sauron serve` and `sauron mcp` declare the credentials: the repository's token and the `http.servers` secrets ([`http`](@/reference/configuration.md#http)). Without the token it fails with `config: invalid: repository: a token is required: set repository.token, --repository-token or the SAURON_REPOSITORY_TOKEN environment variable`. An engine's token stays optional.
- `check`, `get vocabulary` declare none, so they need no token: a repository with no token loads and runs.

## Which engine runs {#which-engine-runs}

The scenarios of a command run on one engine, chosen by `--engine`, else by the engine marked `default: true`, else the only one configured: see [engines](@/reference/configuration.md#engines).

## Parameters {#parameters}

{% raw %}
A run's own values, which scenarios read as `{{ .Parameters.<name> }}`.
{% endraw %}

- Given to `sauron run` with the repeatable `--set name=value`, or, for a run of `-d` or `--git`, `SAURON_PARAMETER_<NAME>` (the name arrives in lower case); the flag wins.
- A name is letters, digits and underscores. They are never in the configuration file: a `parameters` key under `spec` is rejected.
- A project's [index](@/reference/configuration.md#parameters) gives each one a type, a default and a description, and its [values file](@/reference/configuration.md#values-file) gives non-secret values; without an index, a parameter is a string with no default. A run of the project takes the value given, else the values file's, else the default, and checks every value before any scenario starts.

## What's next

- [Configuration](@/reference/configuration.md), for the file and every key it can set
- [Commands](@/reference/commands.md), for the flags each command takes
- [Set a plugin's settings](@/tasks/set-a-plugins-settings.md)
