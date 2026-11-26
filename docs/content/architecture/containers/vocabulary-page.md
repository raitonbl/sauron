+++
title = "Vocabulary page"
description = "The vocabulary page: one self-contained HTML file that sauron vocabulary writes to a file or serves on an address, with the vocabulary document inside it."
weight = 4

[extra]
kind = "view"
audience = ["product-owner", "operator", "developer", "plugin-author"]
level = "overview"
view = "c2"
diagram = "c2-vocabulary-page"
+++

The vocabulary page is what `sauron vocabulary` produces by default: one HTML file that shows every sentence a scenario can use with the configured repository, engine and plugins, every placeholder type and every dynamic value. This view shows who makes it and who reads it; the sections below say what it shows, how it is written or served, and the document inside it. [The vocabulary](@/use/vocabulary.md) links the pages generated for GitLab and GitHub, and the [Overview](@/architecture/containers/overview.md) shows it among the other containers.

{{ <diagram src="c2-vocabulary-page" alt="The operator runs sauron vocabulary on the Sauron CLI. The CLI writes the vocabulary page to a file, or serves it on --addr, as HTML. The operator reads the page in a browser and downloads the vocabulary document from it." /> }}

The operator runs `sauron vocabulary` on the CLI, with `--format html`, the default. The CLI writes the page to the file it is given or, with no file, serves it on `--addr`. The operator reads the page in a browser, and downloads the vocabulary document from it as JSON or YAML, which the page generates itself.

| Element | Type | Role | Details |
|---|---|---|---|
| {{ <ref id="ctx.operator" /> }} | Person | Runs the command and reads the page | A browser, for the page |
| {{ <ref id="ctr.cli" /> }} | Container | Builds the vocabulary from the configuration and the plugins, then writes or serves the page | Go; needs no credentials and calls no Git repository or engine |
| {{ <ref id="ctr.vocabulary" /> }} | Container | Shows the sentences, the types and the dynamic values | HTML, CSS, JavaScript; one file that loads nothing from anywhere else |

## What it shows

The page holds the sentences usable with the configured repository and engine: the Git-only sentences are left out when the engine is not the repository's own CI, and every declared plugin's sentences are added. It also holds every built-in placeholder type, used or not, the configuration's custom types, and every field a dynamic value may read.

- **The header** shows the CLI's version, with its commit on hover, the repository and the engine, and offers the document as `vocabulary.json` and `vocabulary.yaml`.
- **Two tabs:** Sentences, and Types and values. Types and values lists every type, the custom ones tagged "from the configuration", with its schema, and every dynamic value as {% raw %}`{{ .Path }}`{% endraw %}.
- **A search box** over both tabs: every word must match a sentence's text, its description or its placeholders.
- **On the Sentences tab,** a Source menu (All, then core and each plugin, with counts) and Sort: keyword then text (the default), text, or source then keyword then text. Keywords are always in the order Given, When, Then.
- **A row opens** to show its full description, a Copy button, its placeholders with their types' descriptions and schemas, its table's columns and its example. Several rows may be open at once.

The page follows the system's light or dark theme. Without JavaScript it shows a notice.

## Written or served

`--format` chooses the output, `html` by default.

- **With a file,** the page is written there.
- **Without a file,** it is served on `--addr`, by default `127.0.0.1:0`: loopback, on a free port. The command prints `http://<addr>/`, answers only `GET /` (anything else is a 404), and stops on Ctrl-C, letting requests in flight finish for up to 5 seconds. `--addr` is ignored by every other output.

**The engine.** The vocabulary depends on the engine: it comes from `--engine` or from the engine the configuration marks `default: true`. With neither, the command fails with `vocabulary: the vocabulary depends on the engine; set --engine`. `--repository-kind` overrides the repository's kind.

**No credentials.** The command calls no Git repository or engine, so a repository with no token loads all the same, and it takes no `--repository-url`, `--repository-token` or `--parameter`.

**Plugins.** It launches every declared plugin and reads its sentences only. It neither checks the plugins' settings nor reads a `SAURON_PLUGIN_*` variable, and sends no settings, so a setting a plugin would refuse does not stop it.

## The document inside

The page carries the vocabulary as a versioned document, the same one that `--format json` or `--format yaml` writes to the standard output or to a file: `apiVersion: sauron.delfimarime.github.io/v1alpha1`, `kind: Vocabulary`.

- **`metadata`** holds the CLI's version and commit, the repository's kind and the engine's name in the configuration.
- **`spec.types`** lists every type by name, built-in or custom, each with a description and a JSON Schema.
- **`spec.dynamicValues`** lists every path a dynamic value may read, generated from the template data a scenario has.
- **`spec.sentences`** lists the sentences by keyword, then text, then source: each with its keyword, text, description, example, source (`core` or the plugin's name) and parameters, and its block when it takes a table or a doc string. A plugin's sentences are always `Then`.

Every key is always written, except a sentence's `block` and a plugin table's `columns`. A new format of the document gets a new `apiVersion`.
