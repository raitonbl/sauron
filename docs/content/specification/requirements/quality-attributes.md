+++
title = "Quality attributes"
description = "The quality attributes Sauron must hold: security, observability, reliability, performance and maintainability, each stated as one sentence with its acceptance criteria."
weight = 20

[extra]
kind = "requirement"
audience = ["product-owner", "plugin-author", "developer", "operator", "security"]

[[extra.records]]
id = "NFR-MNT-001"
area = "plugin-sdk"
priority = "could"

[[extra.records.criteria]]
id = "NFR-MNT-001.1"
given = "a contract under `plugin-sdk/api/` changed without regenerating the code"
when = "CI runs"
then = "the proto drift check fails"

[[extra.records]]
id = "NFR-OBS-001"
area = "logs"
priority = "should"

[[extra.records.criteria]]
id = "NFR-OBS-001.1"
given = "any command"
when = "it logs"
then = "each log line it writes to the error output is one ECS JSON object with `service.name` and `service.version`"

[[extra.records.criteria]]
id = "NFR-OBS-001.2"
given = "a plugin operation that logs while a scenario runs"
when = "the run ends"
then = "the line is in that scenario's `logs.jsonl`"

[[extra.records]]
id = "NFR-PRF-001"
area = "plugins"
priority = "could"

[[extra.records.criteria]]
id = "NFR-PRF-001.1"
given = "one logical CPU and two plugins"
when = "they launch"
then = "one starts after the other and both are listed in name order"

[[extra.records]]
id = "NFR-REL-001"
area = "network"
priority = "should"

[[extra.records.criteria]]
id = "NFR-REL-001.1"
given = "a server that answers 503 once and then the file"
when = "a download step runs with `http.download.max_attempts` of 3"
then = "the step passes"

[[extra.records.criteria]]
id = "NFR-REL-001.2"
given = "a server that answers 401"
when = "a download step runs"
then = "it fails at once"

[[extra.records.criteria]]
id = "NFR-REL-001.3"
given = "a scenario whose timeout passes during a download"
when = "it does"
then = "the download ends"

[[extra.records]]
id = "NFR-SEC-001"
area = "secrets"
priority = "must"

[[extra.records.criteria]]
id = "NFR-SEC-001.1"
given = "an error or a log line that holds a secret of the configuration"
when = "it is written to the report or to the error output"
then = "`***` stands in the secret's place"

[[extra.records.criteria]]
id = "NFR-SEC-001.2"
given = "a sensitive plugin setting set by its variable"
when = "a log line, a span or an error holds its value"
then = "`***` stands in its place"

[[extra.records.criteria]]
id = "NFR-SEC-001.3"
given = "a run with a parameter"
when = "the run ends"
then = "no report file holds the parameter's name or its value"

[[extra.records.criteria]]
id = "NFR-SEC-001.4"
given = "a configuration with a token and plugin settings"
when = "the run ends"
then = "no report file holds the token or the settings"

[[extra.records]]
id = "NFR-SEC-002"
area = "credentials"
priority = "must"

[[extra.records.criteria]]
id = "NFR-SEC-002.1"
given = "`repository.url` of the form `https://user:token@host`"
when = "a command loads the configuration"
then = "it fails with `config: invalid: repository.url: holds credentials: set repository.token`, and the token is not in the message"

[[extra.records.criteria]]
id = "NFR-SEC-002.2"
given = "a download step with a `Proxy-Authorization` header"
when = "it runs"
then = "it fails saying credentials go in `http.servers`"

[[extra.records.criteria]]
id = "NFR-SEC-002.3"
given = "`auth.token`, a sensitive setting of the plugin `vault`, under `plugins.vault.settings` in the file"
when = "`sauron run` or `sauron validate` starts"
then = "it fails with `plugin \"vault\": settings: auth.token: is sensitive: set SAURON_PLUGIN_VAULT_AUTH_TOKEN`"

[[extra.records.criteria]]
id = "NFR-SEC-002.4"
given = "a server with basic credentials that redirects a download to another host"
when = "the step follows the redirect"
then = "the other host gets no `Authorization` header"

[[extra.records]]
id = "NFR-SEC-003"
area = "isolation"
priority = "must"

[[extra.records.criteria]]
id = "NFR-SEC-003.1"
given = "`SAURON_REPOSITORY_TOKEN` in Sauron's environment"
when = "a plugin starts"
then = "the variable is not in the plugin's environment"

[[extra.records.criteria]]
id = "NFR-SEC-003.2"
given = "a program a scenario runs"
when = "it starts"
then = "it sees `PATH`, `HOME`, `TMPDIR`, `LANG`, `LC_ALL` and the variables `execution.commands.environment` lists, and no variable that starts with `SAURON_`"

[[extra.records.criteria]]
id = "NFR-SEC-003.3"
given = "a container a scenario runs or starts"
when = "it starts"
then = "it has none of the host's environment"

[[extra.records]]
id = "NFR-SEC-004"
area = "archives"
priority = "should"

[[extra.records.criteria]]
id = "NFR-SEC-004.1"
given = "an archive with an entry `../evil`, a symbolic or hard link, a device or a named pipe"
when = "a step reads the archive"
then = "the entry is refused"

[[extra.records.criteria]]
id = "NFR-SEC-004.2"
given = "an archive that expands beyond `archive.max_extracted_size`"
when = "a step reads it"
then = "the step fails"

[[extra.records]]
id = "NFR-SEC-005"
area = "integrity"
priority = "should"

[[extra.records.criteria]]
id = "NFR-SEC-005.1"
given = "a Maven package whose `.sha512` sidecar does not match its bytes"
when = "it is downloaded"
then = "the step fails"

[[extra.records.criteria]]
id = "NFR-SEC-005.2"
given = "an npm package whose bytes do not match its `dist.integrity`"
when = "it is downloaded"
then = "the step fails"

[[extra.records]]
id = "NFR-SEC-006"
area = "web-app"
priority = "unset"

[[extra.records.criteria]]
id = "NFR-SEC-006.1"
given = "`sauron` with no command"
when = "it starts"
then = "it listens on `127.0.0.1` only and prints that address"

[[extra.records.criteria]]
id = "NFR-SEC-006.2"
given = "port 7878 used by another program"
when = "`sauron` starts"
then = "it fails with a message that says the port of `127.0.0.1` is in use, and tries no other port"

[[extra.records.criteria]]
id = "NFR-SEC-006.3"
given = "a request whose `Host` is not `127.0.0.1` or `localhost` with the web app's port"
when = "the web app receives it"
then = "it is refused with status 403 and the code `FORBIDDEN_ORIGIN`"

[[extra.records.criteria]]
id = "NFR-SEC-006.4"
given = "a request that carries the `Origin` of another site"
when = "the web app receives it"
then = "it is refused with status 403 and the code `FORBIDDEN_ORIGIN`"

[[extra.records.criteria]]
id = "NFR-SEC-006.5"
given = "a request that changes state with a body that is not `application/json`"
when = "the web app receives it"
then = "it is refused with status 415 and the code `UNSUPPORTED_MEDIA_TYPE`"

+++

Each section below is one quality attribute: its title, the requirement in one sentence, why it is one, and its acceptance criteria, each with an anchor of its own. [Requirements](@/specification/requirements/_index.md) lists every requirement in one table, with its area, its priority and the features that deliver it.

## The plugin contract checked for drift {#nfr-mnt-001}

The SDK's CI shall fail when the generated plugin gRPC code differs from the protobuf contracts it is generated from.

Extending the vocabulary is safe only while Sauron and a plugin agree on the wire.

{% <devlab.details summary="Source"> %}
The exact values are in [Protocol](@/reference/plugin-contract.md#protocol) and {{ <ref id="ADR-0005" /> }}.
{% </devlab.details> %}

## Structured logs, Sauron's and its plugins' {#nfr-obs-001}

The CLI shall write its log lines and its plugins' as ECS JSON on the error output, keeping the standard output for the command's output.

Operating it: a run inside a pipeline is diagnosed from its logs, and a script must read the output without filtering them out.

{% <devlab.details summary="Source"> %}
The exact values are in [Telemetry](@/reference/telemetry.md).
{% </devlab.details> %}

## Plugin launches bounded by the machine's CPUs {#nfr-prf-001}

The CLI shall launch the declared plugins concurrently, at most one per logical CPU of the machine at once, counted for the whole process, and list them in name order whatever order they finish in.

Operating it: every command but `version` launches every plugin, so many plugins must not cost a start per plugin in sequence, nor start more at once than the machine has CPUs, whatever the number of executions the process runs.

{% <devlab.details summary="Source"> %}
The exact values are in [Hosting plugins](@/concepts/architecture/sauron-cli/hosting-plugins.md).
{% </devlab.details> %}

## A transient network failure does not fail a scenario {#nfr-rel-001}

When a download or a registry request fails transiently, the CLI shall retry it with a doubling backoff up to its configured attempts, the scenario's timeout ending it first when it comes first.

Operating safely: a verdict on the CI must not flip because a file server hiccuped.

{% <devlab.details summary="Source"> %}
The exact values are in [Configuration](@/reference/configuration.md#configuration).
{% </devlab.details> %}

## Secrets masked in every output {#nfr-sec-001}

The CLI shall write `***` in place of each credential of the configuration and each sensitive plugin setting in every output, and write to the report no run parameter and no secret of the configuration.

Operating safely: a run holds tokens for the Git host and the engine, and its report and logs are kept and shared.

{% <devlab.details summary="Source"> %}
The exact values are in [Telemetry](@/reference/telemetry.md) and [Report directory](@/reference/report-directory.md).
{% </devlab.details> %}

## Each credential in its one place {#nfr-sec-002}

The CLI shall keep each credential in its one place: it refuses one written in a URL, in a step's header or as a sensitive plugin setting in the configuration, and sends a server's credential to that server only.

Operating safely: a secret in a URL, a feature file or a committed configuration is printed, recorded and shared.

{% <devlab.details summary="Source"> %}
The exact values are in [Configuration](@/reference/configuration.md#configuration).
{% </devlab.details> %}

## Plugins, programs and containers get none of Sauron's secrets {#nfr-sec-003}

The CLI shall give a plugin and a container none of its environment, and a program only the allowlisted variables and those `execution.commands.environment` lists.

Operating safely: a scenario runs code Sauron did not write (a plugin, the pipeline's own build) beside the tokens Sauron holds.

{% <devlab.details summary="Source"> %}
The exact values are in [Configuration](@/reference/configuration.md#configuration) and [The language](@/reference/language.md#the-language).
{% </devlab.details> %}

## Archives read safely {#nfr-sec-004}

If an archive holds an unsafe entry or expands beyond `archive.max_extracted_size` or `archive.max_entries`, then the CLI shall refuse it.

Operating safely: the archive under test is the output of the pipeline under test, so it is untrusted input.

{% <devlab.details summary="Source"> %}
The exact values are in [Configuration](@/reference/configuration.md#configuration).
{% </devlab.details> %}

## Downloaded packages checked for integrity {#nfr-sec-005}

If a downloaded package does not match the checksum its registry publishes, then the CLI shall fail the step.

Operating safely: an assertion on a package means nothing if the bytes checked are not the bytes published.

{% <devlab.details summary="Source"> %}
The exact values are in [The language](@/reference/language.md#the-language).
{% </devlab.details> %}

## The web app answers only its own computer {#nfr-sec-006}

The CLI shall serve the web app on the loopback interface only, and refuse a request whose host or origin is not the web app's own address.

Operating safely: the web app starts executions that change real repositories with the repository's token, as the user who started it.

{% <devlab.details summary="Source"> %}
The exact values are in [Web app](@/concepts/web-app.md#how-it-is-reached) and [`web`](@/reference/configuration.md#web).
{% </devlab.details> %}
