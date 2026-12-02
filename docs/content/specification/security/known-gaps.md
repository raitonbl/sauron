+++
title = "Known gaps"
description = "What the controls leave open, threat by threat, and the threats no control answers: each accepted for release 1 as a residual risk."
weight = 30

[extra]
kind = "reference"
audience = ["security", "operator", "developer"]
+++

Each row is one item a threat's section of [Threats](@/specification/security/threats.md) lists under "What remains", or a threat that no control answers. Every row is accepted for release 1 as a residual risk.

| Threat | What remains | Accepted |
|---|---|---|
| {{ <ref id="THR-001" /> }} | A sensitive number is masked as the text its variable gave; a plugin that prints it in another form prints it unmasked. | Accepted for release 1 |
| {{ <ref id="THR-001" /> }} | Only the credentials and the sensitive settings are masked: a plugin setting its schema does not declare sensitive is written as it is. | Accepted for release 1 |
| {{ <ref id="THR-001" /> }} | Credentials that Sauron reads from the host's own files are not among the secrets: a `netrc` file's, those of Maven's `settings.xml`, an npm client's and the image credentials Docker and Podman keep. | Accepted for release 1 |
| {{ <ref id="THR-001" /> }} | An error raised before the configuration is loaded is not masked. | Accepted for release 1 |
| {{ <ref id="THR-001" /> }} | A secret is matched only as Sauron holds it, so an encoded form of it, such as base64 or URL encoding, is not recognised. | Accepted for release 1 |
| {{ <ref id="THR-002" /> }} | The configuration file still takes each credential in its own key: the repository's `token`, an engine's `token`, `http.proxy.password` and a server's `password`, `token` or `value`. | Accepted for release 1 |
| {{ <ref id="THR-002" /> }} | Only the user and password of a URL are refused; a token in a URL's query, in the configuration or in a download step, is accepted. | Accepted for release 1 |
| {{ <ref id="THR-002" /> }} | Only three headers and the matched server's header are refused; a credential in a step's header of any other name is sent as written. | Accepted for release 1 |
| {{ <ref id="THR-002" /> }} | A plugin setting its schema does not declare sensitive is read from the configuration like any other, so a secret the plugin author left unmarked may be written in the file. | Accepted for release 1 |
| {{ <ref id="THR-002" /> }} | `sauron show vocabulary` and `sauron export vocabulary` check no plugin setting, so they do not refuse a sensitive setting written in the configuration. | Accepted for release 1 |
| {{ <ref id="THR-003" /> }} | The Argo Server's token and an npm registry's credential read from the host's files rely on Go's own rule alone, which keeps the `Authorization` header on a redirect to the same host name, on another scheme or port, and to one of its subdomains. | Accepted for release 1 |
| {{ <ref id="THR-004" /> }} | A plugin is sent its own settings, its sensitive ones included; Sauron checks only that its binary exists and is executable, so what that code does with them is not checked. | Accepted for release 1 |
| {{ <ref id="THR-004" /> }} | A plugin runs on the operator's host as Sauron's own user, so the files that user can read are not hidden from it: the configuration file and the host's files Sauron reads credentials from. | Accepted for release 1 |
| {{ <ref id="THR-005" /> }} | A variable `execution.commands.environment` lists reaches every program, whatever it holds, unless its name starts with `SAURON_`. | Accepted for release 1 |
| {{ <ref id="THR-005" /> }} | A program runs on the operator's host as Sauron's own user, with its own environment, folder and process group and no other isolation, so the files that user can read are not hidden from it. | Accepted for release 1 |
| {{ <ref id="THR-005" /> }} | A container runs on the container engine the host's variables name, on the host they name; Sauron checks neither that engine nor the transport to it. | Accepted for release 1 |
| {{ <ref id="THR-006" /> }} | An archive within the limits is read as it is: by default a sentence may read or extract up to 2GiB and 100000 entries, and the limit is drawn by each sentence, not by the scenario, so several sentences of one scenario may each extract that much. | Accepted for release 1 |
| {{ <ref id="THR-006" /> }} | Only the zstd and xz decoders have their memory capped by Sauron. | Accepted for release 1 |
| {{ <ref id="THR-006" /> }} | A plugin's sentence that opens an archive is not covered: nothing under `archive` reaches a plugin. | Accepted for release 1 |
| {{ <ref id="THR-006" /> }} | An `archive.max_extracted_size` or `archive.max_entries` of 0 or less means no limit, as [Configuration](@/reference/configuration.md#configuration) says, so that check then bounds nothing. | Accepted for release 1 |
| {{ <ref id="THR-007" /> }} | A package whose registry publishes no checksum is not checked. | Accepted for release 1 |
| {{ <ref id="THR-007" /> }} | An npm `dist.integrity` with no sha512, sha256 or sha1 entry whose digest decodes, such as one that holds only a sha384 entry, is ignored without an error, and with no `dist.shasum` the tarball is not checked. | Accepted for release 1 |
| {{ <ref id="THR-007" /> }} | A package file is kept by its URL: when the scenario already downloaded that URL, the package sentence reuses that file and no checksum is compared. | Accepted for release 1 |
| {{ <ref id="THR-007" /> }} | The checksum comes from the registry that serves the file; Sauron reads no signature and no provenance. | Accepted for release 1 |
| {{ <ref id="THR-007" /> }} | A SHA-1 digest is accepted when it is the strongest the registry publishes. | Accepted for release 1 |
| {{ <ref id="THR-008" /> }} | No control answers it: a scenario that names an image, in an image sentence or a container sentence, sends the host's credential for that image's registry, whichever registry it is; for an image sentence, the token service that registry names receives it too. | Accepted for release 1 |
| {{ <ref id="THR-009" /> }} | No control answers it: a plugin can read the standard input of the `sauron` process that started it, whatever it carries. | Accepted for release 1 |
| {{ <ref id="THR-010" /> }} | No control answers it: any account or program on the computer can use the web app as the user who started it, while it runs. | Accepted for release 1 |
| {{ <ref id="THR-011" /> }} | No control answers it: Sauron runs git against any URI it is given, with no scheme allowlist, as the user who started it. | Accepted for release 1 |

The macOS binaries are not signed: macOS Gatekeeper refuses to open a downloaded binary that is not signed until the user allows it.
