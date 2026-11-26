+++
title = "Status"
description = "What release 1 of Sauron does for each Git host and engine, and what it does not do yet."
weight = 1

[extra]
kind = "narrative"
audience = ["product-owner", "operator", "developer"]
level = "reference"
+++

Release 1 binds every step of a scenario to a provider when `sauron run` starts. This page says what each provider implements and what it leaves out. Planned work is on the [Roadmap](@/project/roadmap.md); what the controls leave open is on [Known gaps](@/security/known-gaps.md).

## What each provider does

A step that no sentence matches errors its scenario as not implemented.

| Provider | Role | What it implements |
|---|---|---|
| GitLab | repository and engine | every repository sentence and every engine sentence |
| GitHub | repository and engine | every repository sentence and every engine sentence |
| Argo Workflows | engine only | every engine sentence but the Git-only ones |

[The vocabulary](@/use/vocabulary.md) lists the sentences for each repository and engine.

## What a provider does not support

| Provider | Not supported |
|---|---|
| GitHub | a stage, job artifacts, a start on a pull request; approvals take no variables |
| GitLab | workflow artifacts |
| Argo Workflows | a stage, the `CANCELED` status, artifact downloads; a start on the branch needs a named branch, as Argo has no default branch |

## Git-only sentences

`the workflow is started on the merge request`, `a workflow should be triggered` and `no workflow should be triggered` need the repository's own CI as the engine. With another engine they fail when they run, and `sauron validate` reports each of them beforehand.

## What is not done yet

- The integration tests run the built binary against local fixtures and a server the test serves itself. Running them against the public GitHub service is still to do.
- The macOS binaries are not signed.
- A release of the plugin SDK is a Git tag made by hand; no release workflow exists.

{% <deep title="Exact rules"> %}
The source of truth is the READMEs:

- [Status in the root README](https://github.com/Delfimarime/sauron/blob/main/README.md): what `run` binds.
- [The language](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-language): the Git-only sentences and what each provider does not support.
- [What the integration tests check](https://github.com/Delfimarime/sauron/blob/main/integration-test/README.md#what-it-checks-and-how): the black box and the setup still to do.
- [CI in the CLI README](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#ci): the unsigned macOS binaries.
{% </deep> %}
