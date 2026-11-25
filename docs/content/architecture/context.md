+++
title = "System context"
description = "Sauron seen from outside: the people who use it and the systems it drives, downloads from and reports to."
weight = 1

[extra]
kind = "view"
audience = ["product-manager", "product-owner", "operator", "developer", "security"]
level = "overview"
view = "c1"
diagram = "c1-context"

[[extra.elements]]
id = "ctx.operator"
name = "Operator"
type = "Person"
technology = ""
does = "Writes feature files and the configuration, runs the sauron commands and reads what a run reports."
source = "cli/README.md#commands-and-flags"

[[extra.elements]]
id = "ctx.pluginauthor"
name = "Plugin author"
type = "Person"
technology = "Go, plugin-sdk"
does = "Builds a plugin binary with plugin-sdk to add sentences to the vocabulary."
source = "plugin-sdk/README.md#packages"

[[extra.elements]]
id = "ctx.sauron"
name = "sauron"
type = "Software system"
technology = "Go"
does = "Runs Gherkin scenarios written in a closed vocabulary against CI engines, and writes a report of the run."
source = "README.md#modules"

[[extra.elements]]
id = "ctx.githost"
name = "Git host"
type = "External system"
technology = "GitLab, GitHub"
does = "Holds the project a scenario changes: its branches, staged files, commits and merge requests."
source = "cli/README.md#configuration"

[[extra.elements]]
id = "ctx.engine"
name = "Workflow engine"
type = "External system"
technology = "GitLab CI, GitHub Actions, Argo Workflows"
does = "Runs the workflows a scenario starts or follows, and is asserted on: jobs, logs, artifacts and status."
source = "cli/README.md#configuration"

[[extra.elements]]
id = "ctx.plugin"
name = "Plugin"
type = "External system"
technology = "gRPC, go-plugin"
does = "An out-of-process extension that sauron starts and calls to run the sentences it adds."
source = "cli/README.md#plugins-internalintegrationplugin"

[[extra.elements]]
id = "ctx.artifacts"
name = "File servers and registries"
type = "External system"
technology = "HTTP, Maven, npm, container registries"
does = "Serve the files, packages and images that a scenario downloads or checks."
source = "cli/README.md#configuration"

[[extra.elements]]
id = "ctx.collector"
name = "Telemetry collector"
type = "External system"
technology = "OTLP"
does = "Optional: receives the traces sauron exports when OTEL_TRACES_EXPORTER is otlp."
source = "cli/README.md#telemetry"

[[extra.elements]]
id = "ctx.report"
name = "Report directory"
type = "File store"
technology = "Files on disk"
does = "Where a run writes its report: the overview, and the logs and traces of the run and of each scenario."
source = "cli/README.md#report-directory"
+++

{{ <diagram src="c1-context" alt="sauron at the centre. The operator runs it and reads its report directory. It changes a Git host, follows a workflow engine, downloads from file servers and registries, starts and calls plugins that a plugin author builds, writes the report directory and optionally exports traces to a telemetry collector." /> }}

{% <takeaways> %}
- The operator runs `sauron`; it drives a Git host and a workflow engine and downloads from file servers and registries.
- Everything a run produces goes to the report directory, and its traces optionally to a telemetry collector.
- Plugins are separate processes that sauron starts: adding sentences never changes sauron itself.
{% </takeaways> %}

Sauron takes a feature file or a book of them, binds each sentence to a Git host, a workflow engine, a download, a program or container it runs on its own host, or a plugin, and writes the outcome of every scenario to the report directory. Containers run through the container CLI the configuration names, `docker` or `podman`; this view does not show that CLI yet. The table below defines each element once; the containers inside `ctx.sauron` come with the container view.

{% <callout kind="inferred"> %}
The operator is one role here. The repository does not separate the person who writes scenarios from the one who runs them, and it does not say where `sauron` runs; the view shows neither.
{% </callout> %}

{% <deep title="For engineers: where each element comes from"> %}
- The Git host, the workflow engine and their kinds (`gitlab`, `github`, `argo-workflows`) are set in the configuration: see `cli/README.md#configuration`. A CI engine is the repository's own, so GitLab CI and GitHub Actions are reached through the same host.
- Downloads go to HTTP servers, Maven and npm registries and container registries, each configured separately; see `cli/README.md#configuration`.
- The plugin is the process the launcher of `internal/integration/plugin` starts; the plugin author's side is the `plugin-sdk` module (`README.md#modules`).
- Traces are written to the report whether or not a collector is set; the collector is used only when `OTEL_TRACES_EXPORTER` is `otlp`; with `console` the spans go to stderr (`cli/README.md#telemetry`).
{% </deep> %}
