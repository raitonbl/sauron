+++
title = "Configuration"
description = "The file you write, the variables and flags that override it, where each credential goes, how servers, registries and plugins are declared, and what a wrong value does."
weight = 5

[extra]
kind = "narrative"
audience = ["operator"]
level = "detail"
+++

The configuration says where and how your scenarios run, so that no scenario holds an address, a credential or a timeout ({{ <ref id="ADR-0003" /> }}). You write it once for your repository, your engines and your plugins.

{% <takeaways> %}
- Every setting goes under `spec`, in a file that opens with `apiVersion` and `kind`. Values are decoded strictly, so a typo or a wrong type fails the load by its path ({{ <ref id="ADR-0021" /> }}).
- A value comes from the file, from a `SAURON_` variable or from `--set`. Prefer variables for credentials; only `run` needs them.
- Registries and their credentials come from a server you declare or from your host's own tool files ({{ <ref id="ADR-0025" /> }}), and each plugin is declared by name.
{% </takeaways> %}

## What you need

A project on GitLab or GitHub and, for `sauron run`, a token for it. `validate` and `vocabulary` need no token.

## The file

The file opens with a header, and every setting goes under `spec`:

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

- `repository` is the Git host project a scenario changes: its `kind` is `gitlab` or `github`.
- Each entry of `engines` is the repository's own CI (`$ref: repository`) or an Argo Workflows server. `--engine <name>` picks the engine of a command, else the one marked `default: true`. With neither, `run` and `validate` use the repository's own CI, and `vocabulary` fails, asking for `--engine`.
- `execution` sets the run's concurrency, how long a scenario may take and what is cleaned up after it.
- `types` defines custom placeholder types for plugins' sentences ([Writing scenarios](@/use/language.md)).

## Where a value comes from

- `--config` names the file, and `--set key=value`, repeatable, overrides one key with no `spec.` prefix: `--set execution.scenario_timeout=45m`.
- A variable uses the `SAURON_` prefix: `SAURON_EXECUTION_SCENARIO_TIMEOUT`. It overrides only a key that the file or the defaults already have, so it cannot declare a custom type or a plugin. `--set` can.
- A run's parameters are never in the file: you give them with `--parameter name=value` or `SAURON_PARAMETER_<NAME>`.
- A key the configuration does not know fails the load, naming its path (`config: invalid: unknown keys execution.timeout, http.servers[nexus].security.realm`). A value in the file must have the YAML type its key declares, so `concurrency: "2"` fails, while `--set execution.concurrency=2` is the number 2.

## Where credentials go

The repository's token is set in `repository.token`, with `--repository-token` or with `SAURON_REPOSITORY_TOKEN`, which the example above prefers. Without one, `sauron run` fails at once and names those three ways. An engine's token stays optional. The same preference holds for the proxy's password (`SAURON_HTTP_PROXY_PASSWORD`) and for a server's token (`SAURON_HTTP_SERVERS_<NAME>_SECURITY_TOKEN`, which fills a server declared in the file). A sensitive plugin setting comes only from its `SAURON_PLUGIN_<NAME>_<PATH>` variable, and the file is refused. The credentials of the configuration read `***` in the logs and the traces.

## Servers, registries and plugins

`http.servers` names a URL prefix and the credential its requests carry. The package and image sentences read their registries from `registries`:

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

A Maven or npm registry is a server you declare, or what the host's own tool files give: Maven's `settings.xml`, and npm's, pnpm's or Yarn's files. Image credentials are the host's too, Docker's or Podman's. Sauron reads those files itself and runs no package client.

Every plugin is declared by name under `plugins`, with its `file` and, optionally, its `settings`. Sauron checks the settings against the schema the plugin declares, and `run` and `validate` launch every declared plugin to do so. `--set plugins.<name>.settings.<key>=<value>` works, and the environment cannot declare a plugin.

## What you get

A configuration that each command loads once, before anything else starts, and checks for its structure. A command then asks for what it needs: `run` the credentials, `validate` and `vocabulary` none.

The credentials of the configuration read `***` in the logs and the traces; see [what is masked](@/use/telemetry.md#what-is-masked). Sauron checks a plugin's settings against the schema the plugin declares, and a sensitive setting comes only from its SAURON_PLUGIN_ variable: see [Settings](@/extend/settings.md). `execution` sets the run's concurrency; see [Books and groups](@/use/books-and-groups.md) for how a book and its groups use it.

{% <deep title="Exact rules"> %}
The source of truth is the CLI README, and the plugin's side is the SDK's:

- [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration): the header, the sources, the types of values, the requirements per command, and every key with its default and limit: `repository`, `engines`, `execution`, `plugins`, `types`, `http`, `archive`, `registries`.
- [Telemetry](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#telemetry): what is masked.
- [Settings schema](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#settings-schema): how a plugin declares its settings.
{% </deep> %}
