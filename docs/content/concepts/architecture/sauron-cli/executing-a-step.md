+++
title = "Executing a step"
description = "How the CLI carries out one step of a scenario: the catalog binds it, the runtime fills and converts its values and calls its method, and the providers and the toolkit act on the systems around Sauron."
weight = 20

[extra]
kind = "view"
audience = ["developer", "security"]
view = "c3"
diagram = "c3-cli-integration"

[[extra.elements]]
id = "cmp.int.vocabulary"
name = "Core sentences"
type = "Component"
details = "Go. Package `internal/execution/integration`. The core table is the one source of the built-in sentences: `coreSource` feeds it to the catalog."
role = "Every built-in sentence, declared once in the core table with its expression, keyword, description, example, table columns, whether it is Git-only, whether it starts a workflow on a merge request, and the method it calls on the scenario's driver or toolkit; the decoders of its tables."

[[extra.elements]]
id = "cmp.int.catalog"
name = "Catalog"
type = "Component"
details = "Go. Package `internal/execution/integration`. `SentenceCatalog.Bind` binds every definition of a scenario with its `ScenarioScope{Driver, Tools, State}`; `SentenceCatalog.Check` and `SentenceCatalog.Definitions` serve validate and vocabulary. Its sources are `coreSource` and the plugins' registry, core first, then plugins by name."
role = "The one catalog of sentences, core and plugins', read by run, validate and vocabulary. Compiles each definition against the run's types, rejects a text declared twice, marks what the engine cannot carry out, checks a step's literal values and binds every definition for a scenario."

[[extra.elements]]
id = "cmp.int.initializer"
name = "Scenario initializer"
type = "Component"
details = "Go. Package `internal/execution/integration`. It gives each scenario a sealed State, its folder inside its feature file's folder, a binder and one driver, then binds every sentence. Its cleanup calls `Driver.Cleanup`, then `Toolkit.Cleanup`, then removes the folder."
role = "Implements the binding contract of the service layer. Gives each scenario its State, its folder, a binder, a driver and a toolkit, binds every sentence, reports the engine facts as steps change them, and registers the driver's and the toolkit's cleanup."

[[extra.elements]]
id = "cmp.int.runtime"
name = "Runtime"
type = "Component"
details = "Go. Package `internal/execution/integration/runtime`. `runtime.ParameterTypes` is the registry of placeholder types, `runtime.Declare` compiles a sentence's declaration against it, and the binder's `Invoker` calls a `runtime.Method` of the driver or the toolkit."
role = "How a step runs, with nothing service-specific: the registry of placeholder types, a sentence's compiled declaration, the binder that fills, converts and invokes, the dynamic values' resolver and the scenario's State."

[[extra.elements]]
id = "cmp.int.contracts"
name = "Contracts"
type = "Component"
details = "Go. Package `internal/execution/integration/service`. Its contracts are `Repository`, `Engine`, `GitEngine` and `MergeRequestStarter`."
role = "What a provider and a tool implement: Repository, Engine, GitEngine and MergeRequestStarter, the roles of the State each sees, the status model, the table schemas and the toolkit's contracts. A contract method sets no timeout of its own."

[[extra.elements]]
id = "cmp.int.lifecycle"
name = "Service building blocks"
type = "Component"
details = "Go. Packages `internal/execution/integration/service/lifecycle` and `internal/execution/integration/service/expect`. `lifecycle.Worktree`, `lifecycle.RunTracker` and `lifecycle.UndoStack` are the worktree, the workflow runs and the undo stack; `expect.Expectations` holds the workflow and job expectations."
role = "The rules every built-in provider shares: the worktree behind the repository sentences, locating the workflow run a step refers to, a scenario's undo stack, and every workflow and job expectation."

[[extra.elements]]
id = "cmp.int.providers"
name = "Built-in providers"
type = "Component"
details = "Go. Packages `internal/execution/integration/builtin`, `builtin/gitlab`, `builtin/github` and `builtin/argo`. One `builtin.Driver` per scenario comes from the `builtin.DriverFactory`, which has one switch per kind: it builds the Git host's client from the repository kind and the engine from the engine kind, an unknown kind is an error and no kind falls back to another. The GitLab and GitHub providers' CI embeds their `Repository` and uses the same client, so the repository and the engine that is its own CI share one host; the standalone engine is Argo Workflows, reached through its REST API."
role = "The driver factory and each scenario's Driver: the Git host's provider for both repository and engine when the engine is its own CI, or its Repository paired with Argo Workflows. Compiled in and run in process."

[[extra.elements]]
id = "cmp.int.toolkit"
name = "Toolkit"
type = "Component"
details = "Go. Package `internal/execution/integration/builtin` and its tool packages, with `internal/execution/integration/service/workspace`. The `Toolkit` is built per scenario and takes CI artifacts through `service.ArtifactSource`, which the driver embeds. Providers and tools never import each other: the tools are flat packages under `builtin`, and the `Toolkit` joins them through consumer-side interfaces."
role = "The built-in tool steps, built per scenario on its workspace, State and driver: downloads, checksums, archives, CI artifacts, files, packages, images, local programs and containers."
+++

Executing a step is what the [Sauron CLI](@/concepts/architecture/sauron-cli/_index.md) does for each step of a scenario while [Running a project](@/concepts/architecture/sauron-cli/running-a-project.md): it starts when the execution service announces the step and ends when the step's end is announced, with its error or none. A step of a plugin's sentence is answered by the plugin, as in [Serving a plugin call](@/concepts/architecture/sauron-plugin/serving-a-plugin-call.md), and a cancel fails the step that runs, as in [Drain and cancel](@/concepts/architecture/sauron-cli/drain-and-cancel.md).

Its component view opens the CLI at its integration: the language of its scenarios and what carries it out, from the core sentences and the catalog to the runtime that runs a step, the contracts, the providers and the toolkit. A sentence is declared once, in the core table or by a plugin, and the catalog is the one place every command reads them from. The runtime runs any step the same way, and what is service-specific sits behind the contracts. A scenario gets its own State, folder, driver and toolkit, and its cleanup runs whatever its outcome.

The systems around the CLI are those of [System context](@/concepts/architecture/system-context.md), by role, and the container runtime is a container of Sauron in [Containers](@/concepts/architecture/containers.md).

{{ <diagram src="c3-cli-integration" alt="Inside the Sauron CLI: the scenario initializer binds every sentence with the catalog, gives each scenario a State and a binder from the runtime, gets its driver from the built-in integrations and builds its toolkit. The catalog reads the core sentences and compiles them against the runtime's types; the core sentences name methods of the contracts. The runtime invokes a step's method on the driver or the toolkit. The built-in integrations implement Repository, Engine and GitEngine, build on the service building blocks, call the API of the Git Repository Server for the Git repository and its built-in engine, and call the Argo Server's API of the CI Workflow Engine. The toolkit implements the toolkit's contracts, fetches CI artifacts through the built-in integrations, downloads and checks files and packages from Artifactory, reads image manifests and configs there, and runs, starts and removes containers with the container runtime." /> }}

The {{ <ref id="cmp.int.initializer" /> }} binds every sentence of a scenario with the {{ <ref id="cmp.int.catalog" /> }}, and asks the {{ <ref id="cmp.int.providers" /> }} for the scenario's driver and builds its {{ <ref id="cmp.int.toolkit" /> }}. The catalog reads its sources, the {{ <ref id="cmp.int.vocabulary" /> }} and the plugins' registry in {{ <ref id="cmp.host.registry" /> }}, and compiles each definition with the {{ <ref id="cmp.int.runtime" /> }}. The runtime's binder invokes the method of a step on the driver or on the toolkit.

The built-in integrations for GitLab, GitHub and Argo Workflows build on the {{ <ref id="cmp.int.lifecycle" /> }}. They call the API of the {{ <ref id="ctx.gitserver" /> }}, through a client over the graph's HTTP client, for the repository and for its own CI, and the REST API of Argo on the {{ <ref id="ctx.ciengine" /> }}; this view draws one arrow to the Git Repository Server for both of the first two, and [Containers](@/concepts/architecture/containers.md) names the two roles it provides, the Git repository and its built-in CI Workflow Engine. The toolkit gets CI artifacts through those integrations, downloads files and packages over HTTP from the {{ <ref id="ctx.artifactory" /> }} and calls the `docker` or `podman` CLI of the {{ <ref id="ctr.containerruntime" /> }}.

## The sequence

{{ <diagram src="seq-step" alt="A sequence over time. The execution service announces that the step started and the report directory's files are rewritten once the report writer has caught up. It calls the step function with the step's text values and block. The runtime opens the State's step scope, fills each dynamic value and converts or decodes each value to the method's parameter. If a value does not fill, convert or decode, the step's error names it and the method is not called. Otherwise the runtime invokes the sentence's method on the driver, which calls the API of the Git host or the engine with the scenario's context; as soon as the step changes the engine facts, the scenario initializer reports them and the scenario's scenario.yaml is rewritten as soon as the report writer has caught up; then an expectation waits until it holds or the context is done. The runtime seals the State and returns the step's error, or none; the step's end is announced and the files are rewritten again once the writer has caught up." /> }}

1. **The events.** {{ <ref id="cmp.run.execution" /> }} announces each step before and after it, those skipped after a failure included. Each step that runs has a span under the scenario's; a step skipped after a failure has none.
2. **The values.** The step function {{ <ref id="cmp.int.runtime" /> }} made takes only text and the block. It opens the State's step scope, fills each dynamic value, then converts or decodes each value to the method's parameter. A value that does not convert fails the step, naming its placeholder, before the method runs.
3. **The call.** The method the sentence is bound to runs: one of the scenario's driver from {{ <ref id="cmp.int.providers" /> }} or of its toolkit, or, for a plugin's sentence, the plugin ([Serving a plugin call](@/concepts/architecture/sauron-plugin/serving-a-plugin-call.md)). It gets the scenario's context as it is, with no timeout of its own; an expectation from {{ <ref id="cmp.int.lifecycle" /> }} keeps checking until it holds or that context is done.
4. **The facts.** When the step changes the branch, the commit, the merge request, the last Git event or the workflow runs, {{ <ref id="cmp.int.initializer" /> }} reports them before the step ends, and the scenario's `scenario.yaml` is rewritten as soon as the report writer has caught up, so a workflow run's URL is there while the step still waits on it.
5. **The end.** The State is sealed and the method's error returned. A failed step skips the rest of the scenario; the cleanup still runs.

The State can be written only while a step runs. A step no sentence matches errors its scenario, naming the step; a Git-only sentence on Argo Workflows fails with the reason. The scenario's timeout bounds every step, and is lifted before the cleanup.

{% <devlab.details summary="For engineers: the types of a step"> %}
The binder converts with `step.Convert` or a table decoder and calls the bound method through a `runtime.Invoker`. A step no sentence matches fails with the runner's "step not implemented" error; a Git-only sentence on another engine with `integration.ErrNotGitEngine`. The facts travel as `ScenarioEngineActivityChangedEvent`, between `StepStartedEvent` and `StepFinishedEvent`.
{% </devlab.details> %}

## Decisions this workflow follows {#decisions}

Each decision below shapes a step of the sequence above, named after its link.

- {{ <ref id="ADR-0025" /> }}: **The events** announce each step before and after it.
- {{ <ref id="ADR-0004" /> }}: **The values** go to a step function made from a sentence the core table or a plugin declares; a step no sentence matches errors its scenario.
- {{ <ref id="ADR-0014" /> }}: **The values** are checked against their placeholders' types, and a custom type of a sentence comes only from the configuration.
- {{ <ref id="ADR-0017" /> }}: **The call** runs in the integration, which the execution service reaches only through the binding contract.
- {{ <ref id="ADR-0018" /> }}: **The call** lands on the scenario's driver, which pairs the built-in Git host and engine compiled into the CLI.
- {{ <ref id="ADR-0002" /> }}: **The call** waits and probes as the configuration says, within the scenario's timeout.
- {{ <ref id="ADR-0019" /> }}: **The call** of a package or image step takes its registry and credentials from the configuration or the host's files, and runs no package client.
- {{ <ref id="ADR-0020" /> }}: **The call** reads and writes the scenario's files by path, in the scenario's own folder.
- {{ <ref id="ADR-0027" /> }}: **The facts** are reported before the step ends, and the scenario's `scenario.yaml` is rewritten as soon as the report writer has caught up.
