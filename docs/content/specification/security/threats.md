+++
title = "Threats"
description = "The threats to Sauron: how each could happen, what it exposes, how it is mitigated and what remains."
weight = 10

[extra]
kind = "threat"
audience = ["security", "developer", "operator", "plugin-author"]

[[extra.records]]
id = "THR-001"
boundary = "TB-5"
stride = "I"
status = "partially-mitigated"
elements = ["ctr.cli", "ctr.report"]

[[extra.records]]
id = "THR-002"
boundary = "TB-1"
stride = "I"
status = "partially-mitigated"
elements = ["ctr.cli"]

[[extra.records]]
id = "THR-003"
boundary = "TB-3"
stride = "I"
status = "partially-mitigated"
elements = ["ctr.cli", "ctx.gitserver", "ctx.ciengine", "ctx.artifactory"]

[[extra.records]]
id = "THR-004"
boundary = "TB-2"
stride = "I"
status = "partially-mitigated"
elements = ["ctr.cli", "ctr.plugin"]

[[extra.records]]
id = "THR-005"
boundary = "TB-4"
stride = "I"
status = "partially-mitigated"
elements = ["ctr.cli", "ctr.containerruntime"]

[[extra.records]]
id = "THR-006"
boundary = "TB-4"
stride = ["T", "D"]
status = "partially-mitigated"
elements = ["cmp.int.toolkit"]

[[extra.records]]
id = "THR-007"
boundary = "TB-4"
stride = "T"
status = "partially-mitigated"
elements = ["cmp.int.toolkit"]

[[extra.records]]
id = "THR-008"
boundary = "TB-4"
stride = "I"
status = "accepted-gap"
elements = ["cmp.int.toolkit", "ctx.artifactory", "ctr.containerruntime"]

[[extra.records]]
id = "THR-009"
boundary = "TB-2"
stride = "I"
status = "accepted-gap"
elements = ["ctr.cli", "ctr.plugin"]

[[extra.records]]
id = "THR-010"
boundary = "TB-5"
stride = ["I", "E"]
status = "accepted-gap"
elements = ["ctr.cli", "ctr.webapp", "ctx.agent"]

[[extra.records]]
id = "THR-011"
boundary = "TB-4"
stride = ["I", "E"]
status = "accepted-gap"
elements = ["ctr.cli", "ctr.webapp"]
+++

Each section below is one threat: how it could happen, what is exposed, how it is mitigated and what remains. The [Threat model](@/concepts/threat-model.md) says how to read them, describes the trust boundaries their flows cross, and lists every threat in one table with its boundary, its STRIDE category and its status.

## A secret of the configuration is disclosed in an output {#thr-001}

A credential from the configuration, or a sensitive plugin setting, becomes readable in the report directory, on the error output or in the lines a command prints.

### How it could happen

{{ <ref id="ctx.sauron" /> }} authenticates to the Git host, the engines, a proxy and HTTP servers with the credentials of the configuration, and in `run` it configures each plugin with its settings, which may hold more. During a command it writes errors, log lines and spans to its outputs, and `validate` prints a line for each feature file; each of them is text that can hold one of those secrets. A plugin's own log lines and spans, which Sauron writes with its own, can hold the settings the plugin was given. A request's URL is recorded on its span with its query, a signature in it included.

### What is exposed

- **The secrets:** the repository's token, each engine's token, the proxy's password, each HTTP server's password, token or header value, and the value of each plugin setting the plugin's schema declares sensitive, which comes only from its `SAURON_PLUGIN_<NAME>_<PATH>` variable.
- **The outputs:** the files of the [report directory](@/reference/report-directory.md), the log lines and spans on the error output, the error a command prints, and `validate`'s lines on the standard output.

### Mitigation

{{ <ref id="CTL-001" /> }} replaces each of those secrets with `***` through one mask per command: built from the credentials once the configuration is loaded, it takes each sensitive setting's value when the plugins start, before any plugin is configured and before any diagnostic is printed. It masks the errors, log lines and spans of a command before they are written, a plugin's among them, the error the command returns and `validate`'s lines. It also drops the query of a span's `url.full`.

Two refusals keep secrets out of where the mask cannot reach: a sensitive setting given in the configuration fails the start of `run` and `validate` ({{ <ref id="NFR-SEC-002.3" /> }}), though the vocabulary commands, which check no setting, neither refuse nor mask it, and a credential inside the repository's URL ({{ <ref id="NFR-SEC-002.1" /> }}) or an engine's fails the load before any mask exists. Two more facts, stated under [Report directory](@/reference/report-directory.md), limit what the report can hold at all: no run parameter is written, not even its name, and the configuration is written without its tokens, passwords and plugin settings.

### What remains

The threat is partially mitigated, because of what the mask leaves out:

- A sensitive number is masked as the text its variable gave. A plugin that prints it in another form, such as `4200000` for a variable set to `4.2e6`, prints it unmasked.
- Only the credentials and the sensitive settings are masked. A plugin setting its schema does not declare sensitive is written as it is, so a secret the plugin author left unmarked is not masked.
- Credentials that Sauron reads from the host's own files are not part of the configuration, so they are not among the secrets: the login and password of a `netrc` file, the credentials of a server in Maven's `settings.xml`, those in an npm client's configuration files, and the image credentials Docker and Podman keep. [Configuration](@/reference/configuration.md#configuration) names those files.
- An error raised before the configuration is loaded is not masked, because the mask is built from the loaded configuration. [Telemetry](@/reference/telemetry.md) says so.
- A secret is matched only as Sauron holds it, so an encoded form of it, such as base64 or URL encoding, is not recognised.

All five are accepted residual risks.

## A credential is written where it is kept and shared {#thr-002}

A token or password written into a URL of the configuration, a header of a download step or a plugin's settings in the configuration travels with the file that holds it, to everyone who reads that file.

### How it could happen

The operator writes the configuration file, and scenario authors write the feature files that {{ <ref id="ctx.sauron" /> }} reads. Both are inputs it takes from the operator's host, and both have places where a credential fits although it does not belong there:

- a user and a password inside a URL: the repository's `url`, an engine's `url`, `http.proxy.url`, a server's `url` under `http.servers`, or the URL of a download step;
- a header of a download step, added with `with the headers` in a feature file;
- a setting of a plugin that the plugin's schema declares sensitive, written under `plugins.<name>.settings`, given with `--set` or set with a `SAURON_PLUGINS_*` variable, which all reach the one configuration.

A secret in a URL, a feature file or a committed configuration is printed, recorded and shared, which is why {{ <ref id="NFR-SEC-002" /> }} keeps each credential in its one place.

### What is exposed

- **The secrets:** the user and password of any of those URLs, a credential sent as a step's `Authorization`, `Proxy-Authorization` or `Cookie` header, and the value of a sensitive plugin setting.
- **Where they would sit:** the configuration file and the feature files, and every copy of them that is committed, shared or printed.

### Mitigation

{{ <ref id="CTL-002" /> }} refuses each of them where it is written:

- Loading the configuration fails on a `repository.url` that holds a user or a password ({{ <ref id="NFR-SEC-002.1" /> }}), and on an engine's URL that holds one; the message does not quote the URL, since nothing masks it. A proxy URL or a server URL with credentials fails the load too, pointing at `username` and `password` or at the server's `security`.
- A download step fails on a `Proxy-Authorization` header, saying that credentials go in `http.servers` ({{ <ref id="NFR-SEC-002.2" /> }}), and so does one with an `Authorization` or `Cookie` header, the header the matched server's security sets, or a URL with `user:pass@`.
- `sauron run` and `sauron validate` fail to start on a sensitive setting found in the configuration, naming the variable to set instead, `SAURON_PLUGIN_<NAME>_<PATH>`, and never its value ({{ <ref id="NFR-SEC-002.3" /> }}).

### What remains

The threat is partially mitigated, because each refusal covers one form of a credential and not the others:

- The configuration file takes each credential in its own key: the repository's `token`, an engine's `token`, `http.proxy.password` and a server's `password`, `token` or `value`. The examples under [Configuration](@/reference/configuration.md#configuration) write the repository's token, the proxy's password and a server's token with the variable to prefer, but a file that holds them loads.
- Only the user and password of a URL are refused. A token in a URL's query, in the configuration or in a download step, is accepted.
- Only three headers and the matched server's header are refused. A credential in a step's header of any other name is sent as written.
- A plugin setting its schema does not declare sensitive is read from the configuration like any other, so a secret the plugin author left unmarked may be written in the file.
- `sauron show vocabulary` and `sauron export vocabulary` check no plugin setting, so they do not refuse a sensitive setting written in the configuration.

All five are accepted residual risks.

## A credential follows a redirect to another host {#thr-003}

The Git host, an engine or an HTTP server answers a request with a redirect, and the token or password sent with the request reaches the host the redirect names.

### How it could happen

{{ <ref id="ctx.sauron" /> }} sends a credential with its requests: the repository's token to the Git host, an engine's token to the Argo Server, a server's credential to each URL that server of `http.servers` matches, and, for an npm registry with no server, the credential the host's npm client configuration holds. Its one HTTP client follows redirects, and the Git hosts answer with them: GitLab sends an artifact's download to its object storage, and GitHub serves an artifact from a signed URL and a job log from a redirect.

Go's own HTTP client drops an `Authorization` header on a redirect to another domain, but not a header of another name, such as the token header GitLab's client sends or a server's custom header, and it keeps `Authorization` on a redirect to the same host name or to a subdomain of it.

### What is exposed

- **The secrets:** the repository's token, an engine's token, each server's credential, whether written in the configuration or read from the host's `netrc` file or Maven's `settings.xml`, and an npm registry's credential from the host's files.
- **To whom:** the host a redirect names, such as GitLab's object storage, the storage behind GitHub's signed URLs, or any host a server redirects a download to.

### Mitigation

{{ <ref id="CTL-002" /> }} keeps each credential to the host it was set for:

- A download that a server of `http.servers` matches drops that server's credential on a redirect to any URL the server does not match, so another host gets no `Authorization` header ({{ <ref id="NFR-SEC-002.4" /> }}). The same holds for a Maven registry, whose credential is a server's.
- The GitLab client drops its token, in each header it may send it in, and the `Referer` on a redirect off the scheme and host of the API.
- An artifact's signed URL on GitHub is fetched with the plain client, without the token, as {{ <ref id="CTL-002" /> }} says. The GitHub client adds its token only to requests for the origin of the API or of its uploads, so a job log's redirect does not get it either.

### What remains

The threat is partially mitigated, because two credentials have no redirect policy of Sauron's own:

- The Argo Server's token and an npm registry's credential read from the host's files rely on Go's own rule alone, which keeps the `Authorization` header on a redirect to the same host name, on another scheme or port, and on a redirect to one of its subdomains.

It is an accepted residual risk.

## A plugin reads Sauron's secrets from its environment {#thr-004}

A plugin is a binary Sauron starts as a process of its own; a process that inherited Sauron's environment could read the repository's token and every other secret given as a variable.

### How it could happen

`sauron run`, `sauron validate`, `sauron show vocabulary`, `sauron export vocabulary` and the web app start every declared plugin, the binary its `file` names, as a {{ <ref id="ctr.plugin" /> }} process of its own.

Sauron's own environment can hold its secrets: `SAURON_REPOSITORY_TOKEN`, `SAURON_HTTP_PROXY_PASSWORD`, a server's `SAURON_HTTP_SERVERS_<NAME>_SECURITY_TOKEN`, and the sensitive settings of every plugin, which come only from their `SAURON_PLUGIN_<NAME>_<PATH>` variables. A plugin that inherited them could read them all, the sensitive settings of the other plugins included.

### What is exposed

- **The secrets:** the repository's token, an engine's token, the proxy's password, each server's secrets and every plugin's sensitive settings, whenever the host gives them as `SAURON_` variables, and any other variable of the host.
- **To whom:** the code of each declared plugin.

### Mitigation

{{ <ref id="CTL-003" /> }} starts each plugin with none of Sauron's environment, so `SAURON_REPOSITORY_TOKEN` is not in it ({{ <ref id="NFR-SEC-003.1" /> }}). A value reaches a plugin only as a setting, which `sauron run` sends with `Configure`, as [Hosting plugins](@/concepts/architecture/sauron-cli/hosting-plugins.md) says.

### What remains

The threat is partially mitigated, because only the environment is withheld:

- A plugin is sent its own settings, its sensitive ones included, with `Configure`. Sauron runs the binary its `file` names as it finds it, checking only that the file exists and is executable, so what that code does with the settings is not checked.
- A plugin runs on the operator's host as Sauron's own user. The files that user can read are not hidden from it: the configuration file, with any credential written in it, and the host's files Sauron reads credentials from, such as a `netrc` file, Maven's `settings.xml`, the npm clients' configuration files and the image credentials Docker and Podman keep.

Both are accepted residual risks.

## A program or a container a scenario runs reads Sauron's secrets {#thr-005}

A scenario runs programs and containers that the pipeline under test built; a process that inherited Sauron's environment could read the tokens Sauron holds.

### How it could happen

A scenario runs content it downloaded. `file "{string}" is run` and `jar "{string}" is run` start a scenario file, such as a CI artifact or a package the scenario saved, as a process on the operator's host. `container "{string}" is run from the image "{string}"` and `container "{string}" is started from the image "{string}"` run an image from a registry, such as one the CI workflows built, through the {{ <ref id="ctr.containerruntime" /> }}'s CLI, `docker` or `podman`. Neither is code Sauron wrote.

Sauron's environment can hold its secrets as `SAURON_` variables, the repository's token among them, and the host's environment can hold other credentials. A program or a container that inherited that environment could read them all.

### What is exposed

- **The secrets:** every `SAURON_` variable of Sauron's environment, the repository's token, the proxy's password, each server's secrets and every plugin's sensitive settings among them, and any other variable of the host.
- **To whom:** each program and container a scenario runs.

### Mitigation

{{ <ref id="CTL-003" /> }} gives each of them only what it needs:

- A program gets `PATH`, `HOME`, `TMPDIR`, `LANG` and `LC_ALL` when the host sets them, the variables `execution.commands.environment` lists, and no variable that starts with `SAURON_`: such a name is refused when the configuration loads and never passed, even listed ({{ <ref id="NFR-SEC-003.2" /> }}). It runs in a new empty folder under the scenario's, with stdin closed.
- A container gets none of the host's environment: Sauron passes it no variable and no volume ({{ <ref id="NFR-SEC-003.3" /> }}). The engine variables the host sets reach the container runtime's CLI only, never a container and never a program.

[The language](@/reference/language.md#the-language) states both.

### What remains

The threat is partially mitigated, because the environment is all that is withheld:

- A variable `execution.commands.environment` lists reaches every program, whatever it holds, unless its name starts with `SAURON_`. A credential the host keeps under another name, once listed, is given to the programs.
- A program runs on the operator's host as Sauron's own user. Sauron gives it its own environment, folder and process group, and no other isolation, so the files that user can read are not hidden from it: the configuration file, with any credential written in it, and the host's files Sauron reads credentials from.
- A container runs on the container engine that the host's variables name (`DOCKER_HOST`, `DOCKER_CONTEXT`, `CONTAINER_HOST`, `CONTAINER_CONNECTION` and the others [The language](@/reference/language.md#the-language) lists), on the host they name. Sauron passes those variables on as they are and checks neither that engine nor the transport to it.

All three are accepted residual risks.

## An archive under test holds an unsafe entry or expands without bound {#thr-006}

An archive that the pipeline under test built is opened by a sentence of a scenario, and an entry named to leave its folder, an entry that is not a file, or an expansion far beyond the file's size reaches the host.

### How it could happen

A scenario downloads what the pipeline under test built, a release file, a CI artifact or a package, and a sentence opens it as an archive: it looks at the entries, reads one, saves one as a value or extracts one into the scenario's folder. The pipeline under test made that file, so nothing about it is trusted. An entry can be named to leave the folder it is extracted to, with `..` or an absolute path, or be a symbolic or hard link, a device or a named pipe instead of a file or a folder. And an archive can expand to far more than its size: a compressed stream decompresses as it is read, and the sizes an archive declares are only what its author wrote.

### What is exposed

- **The host outside the scenario's folder:** every file a scenario extracts lands in that folder, and an entry named to leave it would not.
- **The process and the disk:** the memory of the `sauron` process while it decompresses, and the disk of the scenario's folder when an entry is extracted.

### Mitigation

{{ <ref id="CTL-004" /> }} checks every entry of an archive once and refuses the whole archive when one entry is unsafe ({{ <ref id="NFR-SEC-004.1" /> }}), so nothing is written from it. The check reads no content, except for a table that checks an entry's size or sha256, whose one pass reads the entries it matches while it checks the others. It counts the bytes it actually reads and inflates against `archive.max_extracted_size`, never the sizes the archive declares, and an archive that expands beyond it fails the step ({{ <ref id="NFR-SEC-004.2" /> }}). It counts the entries against `archive.max_entries` too, and an archive with more fails the step. It also refuses a zstd or xz stream whose window or dictionary is over a fixed cap, before the decoder allocates it.

### What remains

The threat is partially mitigated, because of what the checks leave out:

- An archive within the limits is read as it is. By default a sentence may read or extract up to 2GiB and 100000 entries, and the limit is drawn by each sentence, not by the scenario, so several sentences of one scenario may each extract that much.
- Only the zstd and xz decoders have their memory capped by Sauron, at a window of 128MiB and a dictionary of 64MiB.
- A plugin's sentence that opens an archive is not covered: the `archive` limits and checks belong to Sauron's built-in sentences, and nothing under `archive` reaches a plugin.
- An `archive.max_extracted_size` or `archive.max_entries` of 0 or less means no limit, as [Configuration](@/reference/configuration.md#configuration) says, so that check then bounds nothing.

These four are accepted residual risks.

## A downloaded package is not the bytes its registry published {#thr-007}

A Maven or npm package that a scenario downloads reaches the scenario's folder with bytes that differ from the ones its registry published, and the scenario's assertions judge them.

### How it could happen

A scenario names a package by its coordinate, a Maven artifact or an npm package at a version, and saves it. Sauron asks the registry where the file is, downloads it and keeps it in the scenario's folder as an ordinary scenario file. The bytes that arrive can differ from the bytes the registry published, and nothing in the download itself says so.

### What is exposed

- **The assertions on the package:** a sentence that looks inside the file, checks its checksum or reads one of its entries judges bytes that are not the published ones, so a pass or a failure means nothing about the package.
- **What a later step does with the file:** the alias gives every later step the same file, which a step can read, extract or run.

### Mitigation

{{ <ref id="CTL-005" /> }} hashes the bytes while they are written and compares the hash with the checksum the registry publishes: a Maven file with its `.sha512`, else `.sha256`, else `.sha1` file ({{ <ref id="NFR-SEC-005.1" /> }}), an npm tarball with its `dist.integrity`, else its `dist.shasum` ({{ <ref id="NFR-SEC-005.2" /> }}). The check runs when the file is downloaded. A mismatch fails the step, and the failed download leaves no file behind.

### What remains

The threat is partially mitigated, because of what the check leaves out:

- A package whose registry publishes no checksum is not checked: a Maven file with no checksum file beside it, an npm version with neither `dist.integrity` nor `dist.shasum`.
- An npm `dist.integrity` with no sha512, sha256 or sha1 entry whose digest decodes, such as one that holds only a sha384 entry, is ignored without an error, and with no `dist.shasum` the tarball is not checked.
- A package file is kept by its URL, as a file a step downloads by its URL with no headers is: when the scenario already downloaded that URL, the package sentence reuses that file and no checksum is compared.
- The checksum comes from the registry that serves the file: Maven's checksum file is read from the registry beside the file, and npm's digest from the registry's record of the version. The check shows that the bytes are those the checksum describes; Sauron reads no signature and no provenance.
- A SHA-1 digest is accepted when it is the strongest the registry publishes: Maven's `.sha1` file and npm's `dist.shasum`.

These five are accepted residual risks.

## The host's image credential reaches a registry and the token service it names {#thr-008}

An image or container sentence reaches the registry a scenario names with the credential the host keeps for it, and for an image sentence that registry can pass it to a token service of its choosing.

### How it could happen

The image sentences, such as `the image "{string}" should exist` and `the image "{string}" should have the labels {table}`, read an image's manifest and config from the container registry its reference names. The scenario author writes that reference, so a scenario can name any registry. The {{ <ref id="cmp.int.toolkit" /> }} reads it with the host's default keychain, which gives each request the credential the host keeps for that registry: Docker's `config.json` and credential helpers, or Podman's `auth.json`. `http.servers` does not apply to images, as [Configuration](@/reference/configuration.md#configuration) says, so Sauron sets no rule of its own on where that credential goes.

The container sentences, such as `container "{string}" is run from the image "{string}"`, reach the same credential by a second path. The toolkit runs the docker or podman CLI with `--pull=always`, so the {{ <ref id="ctr.containerruntime" /> }} pulls the image the scenario names. That CLI gets `HOME` from the allowlisted environment and, when the host sets them, `DOCKER_CONFIG`, `XDG_RUNTIME_DIR` and `REGISTRY_AUTH_FILE`, so it pulls with the credential the host keeps for that image's registry, in Docker's `config.json`, a credential helper or Podman's `auth.json`. Sauron sets no rule of its own on where that credential goes.

For the image sentences, the credential is set only on a request for the registry's own host, so a redirect to another host does not carry it. When the registry answers with a token challenge, the credential is sent to the token service the challenge names, to exchange it for a token, and that service may be on another host.

### What is exposed

- **The secrets:** the registry credentials the host keeps for Docker or Podman, for the registry an image's reference names.
- **To whom:** that registry, through the image sentences and through the container runtime's pull, and, for an image sentence, the token service its challenge names.

### Mitigation

No control answers this threat. For an image sentence, Sauron uses the host's keychain and the transport that carries `http.tls` and `http.proxy`, and sets no rule of its own on where the credential goes. For a container sentence, the container runtime's CLI pulls with the host's credential, and Sauron passes it the variables as they are.

### What remains

A scenario that names an image, in an image sentence or a container sentence, sends the host's credential for that image's registry, whichever registry it is; for an image sentence, the token service that registry names receives it too. It is an accepted residual risk.

## A plugin reads what is given on Sauron's standard input {#thr-009}

Each plugin process shares the standard input of the sauron process that started it, so what is piped into a sauron command, or typed in the terminal it runs in, is readable by every plugin.

### How it could happen

`sauron run`, `sauron validate`, `sauron show vocabulary`, `sauron export vocabulary` and the web app start every declared plugin, the binary its `file` names, as a {{ <ref id="ctr.plugin" /> }} process of its own, and that process gets the standard input of the process that starts it, whether or not the host's environment is withheld. Sauron itself reads nothing from its standard input, so what reaches it there is left to the plugins: the content piped into a `sauron` command, or the input of the terminal it runs in.

### What is exposed

- **The data:** whatever the standard input of the `sauron` process carries while its plugins run.
- **To whom:** the code of each declared plugin.

### Mitigation

No control answers this threat. {{ <ref id="CTL-003" /> }} withholds Sauron's environment from a plugin, not its standard input.

### What remains

A plugin can read the standard input of the `sauron` process that started it, whatever it carries. It is an accepted residual risk.

## Another account, program or AI agent on the computer uses Sauron's local interfaces {#thr-010}

The web app's API and its MCP endpoint ask for no credential, so any account, program or AI agent on the computer that runs `sauron` can read what they show and act as the user who started it.

### How it could happen

`sauron` with no command serves the {{ <ref id="ctr.webapp" /> }} on the loopback interface, at a port that is the same at every start unless one is set, and serves Sauron's tools to {{ <ref id="ctx.agent" /> }}s at `/mcp` on the same port. Every account and every program on the computer can reach that interface: another user of a shared machine, a program the user runs, a script that calls the API on purpose, an AI agent the user connects to `/mcp`, and any program on the computer that speaks MCP there. The web app tells none of them apart from the user's own browser. `sauron mcp` serves the same tools to the program that started it.

### What is exposed

- **The data:** the executions, their scenarios, logs and traces, the configuration as the web app shows it, the vocabulary, and the projects of Sauron's home with the text of their feature files, their index and their values file, secret values masked.
- **The actions:** validating and starting an execution, which runs the project's scenarios against the Git host and the engine with the repository's token and the other credentials of the configuration; cancelling or removing an execution; and adding, fetching, changing the ref of and removing a project, through the API or the tools.
- **To whom:** every account, program and AI agent on the computer that runs `sauron`.

### Mitigation

No control answers this threat. The web app listens on the loopback interface only, so nothing outside the computer reaches it. It answers only to the names `127.0.0.1` and `localhost` with its port, refuses a request from another site's page and a body that changes state unless it is JSON, which keeps a web page the user visits from using it, as [The web app](@/concepts/web-app.md) says. `/mcp` runs the same checks and, as the API, asks for no credential. `sauron mcp` listens on nothing: it answers only the program that started it, on its standard input. None of this tells one account or program on the computer from another.

### What remains

Any account or program on the computer can use the web app and its tools as the user who started it, for as long as it runs. Who and what runs on that computer is the user's responsibility. An AI agent acts as the user who started Sauron: removing a project or an execution, cancelling one and fetching a project act at once, with no confirmation from Sauron. The two removals are marked destructive, the other tools that change something are not marked read-only, and whether the agent asks first is the agent's setting, as [AI agents](@/concepts/ai-agents.md#acting-without-confirmation) says. Both are accepted residual risks for release 1.

## Git is run against any URI it is given {#thr-011}

A Git project's URI, given to `sauron run --type git` or added in the web app, is passed to the host's git as it is, so it can name anything git accepts: a remote repository, a path on the computer or a transport that runs a program.

### How it could happen

The URI comes from the operator, on the command line, or from any account or program on the computer that can call the {{ <ref id="ctr.webapp" /> }}, which asks for no credential ({{ <ref id="THR-010" /> }}). Sauron applies no scheme allowlist: `file://` and a local path read a repository on the computer, `ssh://` and `https://` reach any host the machine can, and git's `ext::` transport runs the command it names. Sauron refuses only the arguments [Adding a project](@/concepts/projects.md#adding-a-project) lists: among them a URI or a ref that starts with `-`, which git would read as an option, and an `http` or `https` URI that carries a user name or a password, so that no credential is written into a URI, an API response or a report. The git it runs is the machine's own, with the machine's credential helpers and SSH configuration, and never prompts.

### What is exposed

- **The data:** the repositories the user's git can read, whatever their host, and the files of a local repository, which Sauron then reads as a project.
- **The actions:** a clone, a fetch and a checkout into Sauron's home, and, for a transport that runs a program, that program, as the user who runs `sauron`.
- **To whom:** the operator, and every account and program on the computer that can call the web app.

### Mitigation

No control answers this threat. The choice to accept any URI git takes is the user's, and the refusals above only keep an option or a credential out of the command.

### What remains

Sauron runs git against any URI it is given. Who and what can give one is the same as for the web app ({{ <ref id="THR-010" /> }}). It is an accepted residual risk.
