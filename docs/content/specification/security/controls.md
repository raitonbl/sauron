+++
title = "Controls"
description = "The security controls of Sauron: what each one does, the threats it answers and where it stops."
weight = 20

[extra]
kind = "control"
audience = ["security", "developer", "operator"]

[[extra.records]]
id = "CTL-001"
status = "implemented"
threats = ["THR-001"]
requirements = ["NFR-SEC-001"]
elements = ["cmp.run.cmd", "cmp.run.config", "cmp.run.app", "cmp.run.usecase", "cmp.run.execution", "cmp.run.telemetry", "cmp.host.registry", "cmp.host.logger"]

[[extra.records]]
id = "CTL-002"
status = "implemented"
threats = ["THR-002", "THR-003"]
requirements = ["NFR-SEC-002"]
elements = ["cmp.run.config", "cmp.host.registry", "cmp.int.toolkit", "cmp.int.providers"]

[[extra.records]]
id = "CTL-003"
status = "implemented"
threats = ["THR-004", "THR-005"]
requirements = ["NFR-SEC-003"]
elements = ["cmp.host.launcher", "cmp.int.toolkit", "cmp.run.config"]

[[extra.records]]
id = "CTL-004"
status = "implemented"
threats = ["THR-006"]
requirements = ["NFR-SEC-004"]
elements = ["cmp.int.toolkit", "cmp.run.config"]

[[extra.records]]
id = "CTL-005"
status = "implemented"
threats = ["THR-007"]
requirements = ["NFR-SEC-005"]
elements = ["cmp.int.toolkit"]
+++

Each section below is one control: what it does and its limits, with the threats it answers. The [Threat model](@/concepts/threat-model.md) lists every threat with how far the controls answer it, and [Known gaps](@/specification/security/known-gaps.md) lists what they leave open.

## Secret masking of errors, log lines and spans {#ctl-001}

One mask per command, built from the configuration's credentials and given each sensitive plugin setting when the plugins start, replaces each secret with *** in errors, log lines and spans, before any of them is written.

### What it does

Each command has one mask. It is built from the configuration's credentials: the repository's token, each engine's token, the proxy's password, and each HTTP server's password, token and header value. In `run` and `validate`, when the plugins start, it is given the value of each plugin setting the plugin's schema declares sensitive, a value refused in the configuration included, before any plugin is configured and before any diagnostic is printed. It replaces every occurrence of a secret in a text with `***`, from then on, in every output. A secret that holds another is masked whole.

It sits on every path to an output:

| What is masked | Before it reaches |
|---|---|
| The errors of a step, of a scenario and of the run, carried by the run's events | The report's `overview.yaml` and `bdd.txt`, the lines on the error output and the result |
| The error a command returns, once the configuration is loaded | The error output |
| Each file's path and error in `validate` | The standard output, as the `ok` and `invalid` lines |
| Each log line, in its message and its fields, a plugin's lines included | The error output and the report's `logs.jsonl` |
| Each span's name, status, attributes, events and links, an exception's message among them, a plugin's relayed spans included | The report's `traces.jsonl` and, when `OTEL_TRACES_EXPORTER` is `console`, the error output |

A number whose digits, written in full, hold a secret is written as its masked text in a plugin's log lines and in a span's attributes, so a sensitive number setting reads `***` too. A span's `url.full` also loses its query, which can hold a signature.

### Limits

- A secret is masked whatever its length, so a short one is replaced wherever its text appears, in words that only contain it too.
- A sensitive number is matched as the text its variable gave; printed in another form, it is not masked.
- Only the credentials and the sensitive plugin settings are masked; a plugin's other settings are not, and the control does not look for patterns that resemble a secret.
- A log line is masked string by string, its keys and fixed fields included, so a secret equal to one of them, such as `message` or `sauron`, the `service.name` of every line, is replaced by `***` in every line.
- A value is matched only as Sauron holds it: an encoded form of it, such as base64 or URL encoding, is not masked.
- An error raised before the configuration is loaded is not masked.

{{ <ref id="THR-001" /> }} says what these limits leave open.

{% <devlab.details summary="For engineers: where the mask sits"> %}
- `config.SecretMask`, of {{ <ref id="cmp.run.config" /> }}, is the one rule. `Add` takes more secrets while the command runs; it is safe for concurrent use, and `Mask` takes no lock.
- The base graph of {{ <ref id="cmp.run.app" /> }} builds the command's one mask with `config.NewSecretMask`, and `execute`, of {{ <ref id="cmp.run.cmd" /> }}, masks the error it returns with that mask's `MaskError`; no other code builds one, except `execute` for a command whose graph built nothing. The masked error still wraps the original.
- {{ <ref id="cmp.host.registry" /> }} adds the sensitive values when it checks the settings, before the Configure stage.
- `newMaskedPublish`, of {{ <ref id="cmp.run.execution" /> }}, masks the events before any of the run's monitors sees them; the validate use case, one of {{ <ref id="cmp.run.usecase" /> }}, masks each file's path and error.
- `secretMaskingWriteSyncer` masks the lines of the error output, and `traceFileLogCore` those of `logs.jsonl`; both are part of {{ <ref id="cmp.run.telemetry" /> }}. Both mask each JSON string as it reads unescaped, so a secret the encoder escaped is still found. The log sink of {{ <ref id="cmp.host.logger" /> }} masks the numbers of a plugin's log lines.
- `secretMaskingTraceClient`, of {{ <ref id="cmp.run.telemetry" /> }}, wraps the client of each span output: the files' and the console's.

[Telemetry](@/reference/telemetry.md) and [What is masked](@/reference/telemetry.md#what-is-masked) describe the same paths. The single mask per command is {{ <ref id="ADR-0024" /> }}.
{% </devlab.details> %}

## Credentials refused out of place and kept to their host {#ctl-002}

The configuration's load, the download steps and the plugins' settings check refuse a credential written in a URL, a step's header or the configuration's plugin settings, and each client drops a credential on a redirect to another host.

### What it does

Each credential has one place: its own key of the configuration, the variable that sets it, or the host's own files. The control refuses one written anywhere else, and none of its messages quotes the value it refuses:

| Where the credential is written | When it is refused | The failure |
|---|---|---|
| A user or a password in the repository's `url` or an engine's `url` | When a command loads the configuration | `config: invalid: repository.url: holds credentials: set repository.token`, or `engine "<name>": url: holds credentials: set token`; the URL is not quoted, since nothing masks it |
| A user or a password in `http.proxy.url` or a server's `url` | When a command loads the configuration | `http.proxy.url: holds credentials: set http.proxy.username and http.proxy.password`, or `http.servers "<name>": url: holds credentials: set them under security` |
| `user:pass@` in the URL of a download step | When the step runs | `http: the URL holds credentials: set them in http.servers` |
| An `Authorization`, `Proxy-Authorization` or `Cookie` header of a download step, or the header the matched server's security sets | When the step runs | `http: header "<name>": credentials go in http.servers, never in a step`, or `http: header "<name>": set by server "<server>"` |
| A sensitive plugin setting in the configuration: the file, `--set` or a `SAURON_PLUGINS_*` variable | When `sauron run` or `sauron validate` starts, before any feature file is read | `plugin "vault": settings: auth.token: is sensitive: set SAURON_PLUGIN_VAULT_AUTH_TOKEN`, naming the variable and never the value |

A credential that is in its place is sent only where it was set for. A server's credential is set on the request of a download that server matches, by scheme, host and path prefix, and each client drops it on a redirect to another host:

| Credential | On a redirect |
|---|---|
| A server's credential of `http.servers`, its `security` type `basic`, `bearer`, `header`, `repository`, `netrc` or `maven`, a Maven registry's included | Dropped on a redirect to any URL the server does not match |
| The repository's token on GitLab | Dropped, in each header the GitLab client may carry it in, with the `Referer`, on a redirect off the scheme and host of the first request |
| The repository's token on GitHub | Never sent to the storage: an artifact's signed URL is fetched with the plain client, and the GitHub client adds the token only to requests for the origin of the API or of its uploads |

### Limits

- Only the user and password of a URL are refused; a token in a URL's query is accepted, in the configuration and in a step.
- Only three headers and the matched server's are refused; a credential in a step's header of another name is sent.
- The configuration's own credential keys, the repository's `token`, an engine's `token`, `http.proxy.password` and a server's secrets, take a value written in the file. The control keeps a credential out of URLs, steps and plugin settings, not out of the file.
- Only a setting the plugin's schema declares sensitive is refused in the configuration, and only by `sauron run`, `sauron validate` and the web app: the vocabulary commands check no setting.
- The Argo Server's token, and an npm registry's credential read from the host's files when no server matches, have no redirect policy of Sauron's own. Go's rule keeps their `Authorization` header on a redirect to the same host name, on any scheme or port, or to one of its subdomains.

{{ <ref id="THR-002" /> }} and {{ <ref id="THR-003" /> }} say what these limits leave open.

{% <devlab.details summary="For engineers: where the checks sit"> %}
- The validation of `config.Configuration`, in {{ <ref id="cmp.run.config" /> }}, refuses a URL with a user: the repository's and each engine's without quoting it, because the load runs before the command's mask exists; the proxy's and each server's together with their scheme. `config.Credentials`, the requirement `sauron run` adds, asks for each server's secrets, so `validate` and the vocabulary commands need none.
- The settings stage of {{ <ref id="cmp.host.registry" /> }} runs `unresolvedSettings.resolve`, which reports a sensitive setting found in the configuration as an `extension.SettingError`; the stage adds every sensitive value it meets, a refused one included, to the mask before it returns, so before any diagnostic is printed.
- The `Downloader` of `builtin/http`, part of {{ <ref id="cmp.int.toolkit" /> }}, refuses a URL with a user and the credential headers before a request is made, then sets the matched server's credential, else the authorization an npm registry read from the host's files. Each request gets a copy of the graph's client whose redirect policy deletes the server's header wherever the server does not match, because Go drops `Authorization` on a redirect to another domain but not a custom header.
- `gitlab.NewTokenSafeHTTPClient`, of {{ <ref id="cmp.int.providers" /> }}, gives the GitLab client a copy of the graph's client whose redirect policy deletes `Private-Token`, `Job-Token`, `Authorization` and `Referer` off the scheme and host of the first request. The GitHub `CI` fetches an artifact's signed URL with the graph's plain client; the Argo client sets its bearer token on each request of the graph's client.

[Configuration](@/reference/configuration.md#configuration) describes the same checks.
{% </devlab.details> %}

## Environment isolation of plugins, programs and containers {#ctl-003}

A plugin and a container start with none of Sauron's environment, and a program a scenario runs gets only the allowlisted variables and those the configuration lists, never one that starts with SAURON_.

### What it does

Every plugin, program and container Sauron starts gets an environment built for it, never Sauron's own:

| Process | Its environment |
|---|---|
| A plugin, started in `run`, `validate`, the vocabulary commands and the web app | None of Sauron's. A value reaches a plugin only as a setting, sent with `Configure` |
| A program, `file "{string}" is run` or `jar "{string}" is run` | `PATH`, `HOME`, `TMPDIR`, `LANG` and `LC_ALL` when the host sets them, and the variables `execution.commands.environment` lists; never a variable that starts with `SAURON_` |
| The container runtime's CLI, `docker` or `podman` | The program's variables, and the engine variables the host sets: `DOCKER_HOST`, `DOCKER_CONTEXT`, `DOCKER_CONFIG`, `DOCKER_TLS_VERIFY`, `DOCKER_CERT_PATH`, `CONTAINER_HOST`, `CONTAINER_CONNECTION`, `XDG_RUNTIME_DIR` and `REGISTRY_AUTH_FILE` |
| A container, run or started from an image | None of the host's: Sauron passes it no variable and no volume |

A name in `execution.commands.environment` that starts with `SAURON_`, the binary's prefix, fails the load (`execution.commands.environment "<name>": a SAURON_ variable is never passed to a command`), and the runner drops such a variable even when one reaches it. A program also runs in a new empty folder under the scenario's, with stdin closed, in a process group of its own that is killed once the program exits.

### Limits

- A variable `execution.commands.environment` lists is passed whatever it holds, unless its name starts with `SAURON_`.
- Only the environment is withheld. A plugin and a program run on the operator's host as Sauron's own user, so the files that user can read are not hidden from them.
- A plugin is sent its own settings, its sensitive ones included, with `Configure`; Sauron checks only that its binary exists and is executable.
- A container runs on the container engine the host's variables name; Sauron checks neither that engine nor the transport to it.
- The host's git, which clones and fetches a Git project, is outside this control: it keeps Sauron's environment, so that the machine's credential helpers and SSH configuration apply. Sauron takes out only the variables that point git at another repository (`GIT_DIR`, `GIT_WORK_TREE`, `GIT_INDEX_FILE`, `GIT_OBJECT_DIRECTORY`, `GIT_ALTERNATE_OBJECT_DIRECTORIES`, `GIT_COMMON_DIR`, `GIT_NAMESPACE`, `GIT_PREFIX`) and sets `GIT_TERMINAL_PROMPT=0` and `LC_ALL=C`, so git never asks at a terminal and words its errors the same on every machine.

{{ <ref id="THR-004" /> }} and {{ <ref id="THR-005" /> }} say what these limits leave open.

{% <devlab.details summary="For engineers: where the environment is built"> %}
- The `launcher` of {{ <ref id="cmp.host.launcher" /> }} starts the binary with none of Sauron's environment.
- `process.Runner`, of `builtin/process`, part of {{ <ref id="cmp.int.toolkit" /> }}, builds the environment of each command it starts from its names and that command's extra variables, dropping every name with the binary's prefix. The environment is never nil, because a nil one would pass the host's whole environment.
- `builtin/container`, part of {{ <ref id="cmp.int.toolkit" /> }}, builds the CLI's arguments, `run --rm --pull=always --quiet`, `run -d` and `exec`, with no variable or volume for the container. It hands the engine variables to the same `process.Runner` in the command's own variables, so they reach the CLI and never a program.
- The validation of `config.Commands`, in {{ <ref id="cmp.run.config" /> }}, refuses a listed name with the binary's prefix when the configuration loads.

[Configuration](@/reference/configuration.md#configuration), [The language](@/reference/language.md#the-language) and [Hosting plugins](@/concepts/architecture/sauron-cli/hosting-plugins.md) describe the same environments. The plugin's environment, spans and stderr are {{ <ref id="ADR-0008" /> }}.
{% </devlab.details> %}

## Archive checks before any entry is read {#ctl-004}

The built-in sentences that open an archive check every entry once, refuse an unsafe one, and stop at archive.max_extracted_size and archive.max_entries, counted on the bytes actually read.

### What it does

Each scenario has one archive reader, shared by every sentence that opens an archive. It detects the format from the file's bytes, never from its extension (brotli, which has no magic number, is the one exception), and refuses a file of none of the supported formats, naming the formats it tried.

Then it checks the archive once, in a pass that reads no content, and a refused archive stays refused while the file keeps its path, size and modification time. Reading or extracting an entry is a later pass that stops at the entry, so nothing is written from an unsafe archive. A table that checks an entry's size or sha256 is the exception: it makes one pass that checks the entries and reads the content of each entry it matches, so an entry can be inflated and hashed before a later entry is found unsafe. That pass writes nothing and still fails on the unsafe entry. The checks are:

| Check | What is refused | Limit |
|---|---|---|
| An entry | `..` in its name, an absolute path, a symbolic or hard link, a device, a named pipe | none |
| The number of entries | more than `archive.max_entries`; a tar's pax global headers count | 100000 by default |
| The expansion | more than `archive.max_extracted_size` extracted | 2GiB by default |
| A decoder's memory | a zstd frame declaring a window over the cap, an xz stream declaring a dictionary over it | fixed: 128MiB for zstd, 64MiB for xz |

The expansion is counted on the bytes actually read, never on the sizes the archive declares. One sentence draws on one budget across every pass it makes, and a compressed stream's decompressed bytes count whether a sentence reads them or not. An extracted entry lands in the scenario's folder.

### Limits

- The two limits are the operator's configuration, under `archive`; the defaults above apply when it sets none.
- A `max_extracted_size` or `max_entries` of 0 or less means no limit, as [Configuration](@/reference/configuration.md#configuration) says: that check is then off.
- The budget belongs to one sentence: the limit is not shared by the sentences of a scenario.
- A text check on an entry has no size limit of its own, and what it reads is still bounded by `archive.max_extracted_size`. An entry saved as a value is bounded by `archive.max_saved_entry_size`, 1MiB by default.
- Only the zstd and xz decoders have a memory cap.
- A plugin's sentence is not covered: nothing under `archive` reaches a plugin.

{{ <ref id="THR-006" /> }} says what these limits leave open.

{% <devlab.details summary="For engineers: where the checks sit"> %}
- {{ <ref id="cmp.int.toolkit" /> }} builds each scenario its own `Archiver`, from the `archive` limits and the formats zip, tar, gzip over tar and the other compressions over tar, in that order. The engine holds the safety rules, so a format only walks its entries; a name is checked with `\` read as `/`.
- A `Budget` is shared by the walks of one operation. A format reads what it inflates through `LimitInflated`, which counts every byte, and the engine counts what it reads of the entries apart, so a tar's sparse holes count too.
- The cap of a zstd window and of an xz dictionary is enforced by the decoders, which fail with an error that names the cap.
- {{ <ref id="cmp.run.config" /> }} loads the limits as `Archive`, with `max_extracted_size`, `max_entries` and `max_saved_entry_size`.

[Configuration](@/reference/configuration.md#configuration) describes the limits.
{% </devlab.details> %}

## Package checksums verified while downloading {#ctl-005}

A package downloaded from Maven or npm is hashed as it is written and compared with the checksum its registry publishes; a mismatch fails the step and keeps no file.

### What it does

When a package is downloaded, its registry gives, with the URL of the file, the checksum to check it against:

| Registry | The checksum it publishes, strongest first | If it has none |
|---|---|---|
| Maven | the `.sha512` file beside the package, else `.sha256`, else `.sha1` | nothing is checked |
| npm | `dist.integrity`: the strongest of its sha512, sha256 and sha1 entries whose digest decodes; else `dist.shasum` | nothing is checked |

The bytes go to the file in the scenario's folder and to a hash at the same time, and the check is made when the download ends. A mismatch fails the step with an integrity error that names the URL of the file and both digests, and the failed download leaves no file in the folder. A Maven checksum file that is not a hexadecimal digest of its algorithm's length fails the step too.

### Limits

- A registry that publishes no checksum for a package is not checked.
- An npm `dist.integrity` with no sha512, sha256 or sha1 entry whose digest decodes, such as one that holds only a sha384 entry, is ignored without an error; with no `dist.shasum` either, nothing is checked.
- A package file is kept by its URL, as a file a step downloads by its URL with no headers is. When the scenario already downloaded that URL, the package sentence reuses that file and no checksum is compared.
- The checksum is the one the same registry publishes, so the check says the bytes are those it describes; Sauron reads no signature and no provenance.
- A SHA-1 digest is used when it is the strongest the registry publishes.
- The control covers the package sentences. A file downloaded by its URL is checked only by the checksum sentences a scenario writes.

{{ <ref id="THR-007" /> }} says what these limits leave open.

{% <devlab.details summary="For engineers: where the check sits"> %}
- {{ <ref id="cmp.int.toolkit" /> }} holds one resolver per ecosystem, chosen by the `maven` or `npm` value of the sentence. A resolver returns a `ResolvedPackage` whose `Verify` starts the hash of one attempt, or is empty when the registry published no checksum.
- `Verify` is used while `Workspace.Fetch` writes the file, through one function that serves a package's checksum and a CI artifact's published sha256 digest alike; a mismatch is an `integrity` error. The download goes to a temporary file that is renamed only when it succeeds.

[The language](@/reference/language.md#the-language) describes the check.
{% </devlab.details> %}
