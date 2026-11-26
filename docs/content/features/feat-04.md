+++
title = "Vocabulary"
description = "Sauron lists every sentence, placeholder type and dynamic value a scenario can use with the configured repository, engine and plugins, as a document for tools or as one self-contained page."
weight = 4
slug = "vocabulary"

[extra]
kind = "feature"
audience = ["product-manager", "product-owner", "operator"]
level = "detail"
id = "FEAT-04"
acceptance = ["REQ-F-012.1", "REQ-F-012.2", "REQ-F-012.4", "REQ-F-012.5", "REQ-F-012.6"]

[taxonomies]
requirements = ["REQ-F-012"]
elements = ["ctr.cli", "cmp.run.cmd", "cmp.run.usecase", "cmp.int.vocabulary", "cmp.int.catalog", "cmp.host.registry", "ctr.vocabulary", "ctr.plugin"]
+++

**As an** operator, **I want** to see every sentence my scenarios can use with my repository, engine and plugins, **so that** I write a scenario with the words Sauron knows, offline or behind a firewall too.

```sh
sauron vocabulary --engine ci
```

The command prints `http://<addr>/` and serves the page there until Ctrl-C. The page and the document list each sentence with its example, such as this entry of the document for GitLab with its own CI:

```yaml
- keyword: Then
  text: a workflow should be triggered
  description: Waits until the engine has started a workflow on the scenario's last Git event, a push or a merge request, up to the scenario timeout. Git engines only, the repository's own CI.
  example: a workflow should be triggered
  source: core
  parameters: []
```

{% <takeaways> %}
- Every sentence is listed with its example, for the repository and engine you configured.
- A document for tools (`yaml` or `json`) or one page that loads nothing from elsewhere (`html`).
- No credentials are needed and no Git host or engine is called, but the command needs an engine: `--engine` or the configuration's default one.
{% </takeaways> %}

## Behaviour

**It lists what you can write.** The vocabulary holds the sentences usable with the configured repository and engine, with every declared plugin's sentences added, every built-in placeholder type, used or not, together with the configuration's custom types, and every field a dynamic value may read. Every one of Sauron's own sentences is listed with its example ({{ <ref id="REQ-F-012.1" /> }}).

**The engine decides which sentences.** The command needs an engine, from `--engine` or the configuration's default one, and fails when it has none. With an Argo Workflows engine the Git-only sentences are not listed ({{ <ref id="REQ-F-012.2" /> }}).

**No credentials are needed.** The command calls no Git host and no engine, and a repository with no token loads all the same ({{ <ref id="REQ-F-012.3" /> }}). It launches the plugins to read their sentences only: it neither checks their settings nor sends them.

**`--format` chooses the output.** The default is `html`. With `yaml` or `json` and a file name, the file holds the vocabulary document ({{ <ref id="REQ-F-012.4" /> }}); without a file the document goes to the standard output. An unknown format is an error before anything starts.

**The page is one file.** With `html` and a file name, the file is one page with its styles, its script and the document inside, which requests nothing from another host when it is opened ({{ <ref id="REQ-F-012.5" /> }}). It follows the system's light or dark theme, has a Sentences tab and a Types and values tab, a search box, and offers the document for download.

**Without a file, the page is served.** With `html` and no file, the page is served on `--addr`, by default on the loopback address and a free port. The command prints `http://<addr>/` and serves the page until Ctrl-C ({{ <ref id="REQ-F-012.6" /> }}). It answers only `GET /`, and requests in flight finish for up to five seconds when it stops.

{% <deep title="Exact rules"> %}
The source of truth is the CLI README:

- [The vocabulary](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-vocabulary): what it holds, its outputs and the page.
- [The vocabulary document](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-vocabulary-document): every key of the document and its order.
- [Commands and flags](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#commands-and-flags): the flags of `vocabulary`.
{% </deep> %}

{% <deep title="For engineers: where the vocabulary comes from"> %}
Every built-in sentence is declared once in the {{ <ref id="cmp.int.vocabulary" /> }}, and the {{ <ref id="cmp.int.catalog" /> }} serves the vocabulary the same sentences that `run` binds (`Catalog.Definitions`), a plugin's read from the {{ <ref id="cmp.host.registry" /> }}, which launches the plugins and reads their sentences only. The vocabulary use case of the {{ <ref id="cmp.run.usecase" /> }} builds the vocabulary document, and the {{ <ref id="cmp.run.cmd" /> }} writes the document to a file or the standard output, and the page to a file, or serves the {{ <ref id="ctr.vocabulary" /> }} on `--addr`. The page holds its data inline. The full account is in the CLI README, under [Integration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#integration-internalintegration). The vocabulary as a versioned document and a self-contained page is {{ <ref id="ADR-0018" /> }}.
{% </deep> %}
