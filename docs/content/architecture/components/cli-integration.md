+++
title = "CLI integration"
description = "The CLI's language and what carries it out, from the core sentences and the catalog to the runtime that runs a step, the contracts, the providers and the toolkit."
weight = 2

[extra]
kind = "view"
audience = ["developer", "security"]
level = "detail"
view = "c3"
diagram = "c3-cli-integration"

[[extra.elements]]
id = "cmp.int.vocabulary"
name = "Core sentences"
type = "Component"
details = "Go. Package `internal/integration`. The core table is the one source of the built-in sentences: `coreSource` feeds it to the catalog."
role = "Every built-in sentence, declared once in the core table with its expression, keyword, description, example, table columns, whether it is Git-only and the method it calls on the scenario's driver or toolkit; the decoders of its tables."
source = "cli/README.md#integration-internalintegration"

[[extra.elements]]
id = "cmp.int.catalog"
name = "Catalog"
type = "Component"
details = "Go. Package `internal/integration`. `Catalog.Bind` binds every definition of a scenario with its `Scope{Driver, Tools, Shared}`; `Catalog.Check` and `Catalog.Definitions` serve validate and vocabulary. Its sources are `coreSource` and the plugins' registry, core first, then plugins by name."
role = "The one catalog of sentences, core and plugins', read by run, validate and vocabulary. Compiles each definition against the run's types, rejects a text declared twice, marks what the engine cannot carry out, checks a step's literal values and binds every definition for a scenario."
source = "cli/README.md#integration-internalintegration"

[[extra.elements]]
id = "cmp.int.initializer"
name = "Scenario initializer"
type = "Component"
details = "Go, godog. Package `internal/integration`. It gives each scenario a sealed State, its folder inside its feature file's folder, a binder and one driver, then binds every sentence. Its After hooks call `Driver.Cleanup`, then `Toolkit.Cleanup`, then remove the folder."
role = "Implements the initializer port of the service contracts. Gives each scenario its State, its folder, a binder, a driver and a toolkit, binds every sentence, reports the engine facts as steps change them, and registers the driver's and the toolkit's cleanup."
source = "cli/README.md#integration-internalintegration"

[[extra.elements]]
id = "cmp.int.runtime"
name = "Runtime"
type = "Component"
details = "Go. Package `internal/integration/runtime`. `runtime.Types` is the registry of placeholder types, `runtime.Declare` compiles a sentence's declaration against it, and the binder's `Invoker` calls a `runtime.Method` of the driver or the toolkit."
role = "How a step runs, with nothing service-specific: the registry of placeholder types, a sentence's compiled declaration, the binder that fills, converts and invokes, the dynamic values' resolver and the scenario's State."
source = "cli/README.md#integration-internalintegration"

[[extra.elements]]
id = "cmp.int.contracts"
name = "Contracts"
type = "Component"
details = "Go. Package `internal/integration/service`. Its contracts are `Repository`, `Engine` and `GitEngine`."
role = "What a provider and a tool implement: Repository, Engine and GitEngine, the roles of the State each sees, the status model, the table schemas and the toolkit's contracts. A contract method sets no timeout of its own."
source = "cli/README.md#contracts-internalintegrationservice"

[[extra.elements]]
id = "cmp.int.lifecycle"
name = "Service building blocks"
type = "Component"
details = "Go. Packages `internal/integration/service/lifecycle` and `internal/integration/service/expect`. `lifecycle.Worktree`, `lifecycle.Runs` and `lifecycle.Undo` are the worktree, the workflow runs and the undo stack; `expect.Expectations` holds the workflow and job expectations."
role = "The rules every built-in provider shares: the worktree behind the repository sentences, locating the workflow run a step refers to, a scenario's undo stack, and every workflow and job expectation."
source = "cli/README.md#service-building-blocks-internalintegrationservicelifecycle-serviceexpect"

[[extra.elements]]
id = "cmp.int.providers"
name = "Built-in providers"
type = "Component"
details = "Go. Packages `internal/integration/builtin`, `builtin/gitlab`, `builtin/github` and `builtin/argo`. One `builtin.Driver` per scenario comes from the `builtin.DriverFactory`, which has one switch per kind: it builds the Git host's client from the repository kind and the engine from the engine kind, an unknown kind is an error and no kind falls back to another. The GitLab and GitHub providers' CI embeds their `Repository` and uses the same client, so the repository and the engine that is its own CI share one host; the standalone engine is Argo Workflows, reached through its REST API."
role = "The driver factory and each scenario's Driver: the Git host's provider for both repository and engine when the engine is its own CI, or its Repository paired with Argo Workflows. Compiled in and run in process."
source = "cli/README.md#integration-internalintegration"

[[extra.elements]]
id = "cmp.int.toolkit"
name = "Toolkit"
type = "Component"
details = "Go. Package `internal/integration/builtin` and its tool packages, with `internal/integration/service/workspace`. The `Toolkit` is built per scenario and takes CI artifacts through `service.ArtifactSource`, which the driver embeds. Providers and tools never import each other: the tools are flat packages under `builtin`, and the `Toolkit` joins them through consumer-side interfaces."
role = "The built-in tool steps, built per scenario on its workspace, State and driver: downloads, checksums, archives, CI artifacts, files, packages, images, local programs and containers."
source = "cli/README.md#integration-internalintegration"
+++

This view opens the [Sauron CLI](@/architecture/containers/sauron-cli.md) at its integration: the language of its scenarios and what carries it out, from the core sentences and the catalog to the runtime that runs a step, the contracts, the providers and the toolkit. A sentence is declared once, in the core table or by a plugin, and the catalog is the one place every command reads them from. The runtime runs any step the same way, and what is service-specific sits behind the contracts. A scenario gets its own State, folder, driver and toolkit, and its cleanup runs whatever its outcome.

The systems around the CLI are those of [System context](@/architecture/context.md), by role, and the container runtime is a container of Sauron in [Containers](@/architecture/containers/overview.md). [A step](@/architecture/containers/sauron-cli.md#a-step) follows one step through the runtime and a provider.

{{ <diagram src="c3-cli-integration" alt="Inside the Sauron CLI: the scenario initializer binds every sentence with the catalog, gives each scenario a State and a binder from the runtime, gets its driver from the built-in providers and builds its toolkit. The catalog reads the core sentences and compiles them against the runtime's types; the core sentences name methods of the contracts. The runtime invokes a step's method on the driver or the toolkit. The providers implement Repository, Engine and GitEngine, build on the service building blocks, call the API of the Git Repository Server for the Git repository and its built-in engine, and call the Argo Server's API of the CI Workflow Engine. The toolkit implements the toolkit's contracts, fetches CI artifacts through the providers, downloads and checks files and packages from Artifactory, reads image manifests and configs there, and runs, starts and removes containers with the container runtime." /> }}

The {{ <ref id="cmp.int.initializer" /> }} binds every sentence of a scenario with the {{ <ref id="cmp.int.catalog" /> }}, and asks the {{ <ref id="cmp.int.providers" /> }} for the scenario's driver and builds its {{ <ref id="cmp.int.toolkit" /> }}. The catalog reads its sources, the {{ <ref id="cmp.int.vocabulary" /> }} and the plugins' registry in {{ <ref id="cmp.host.registry" /> }}, and compiles each definition with the {{ <ref id="cmp.int.runtime" /> }}. The runtime's binder invokes the method of a step on the driver or on the toolkit.

The providers build on the {{ <ref id="cmp.int.lifecycle" /> }}. They call the API of the {{ <ref id="ctx.gitserver" /> }}, through a client over the graph's HTTP client, for the repository and for its own CI, and the REST API of Argo on the {{ <ref id="ctx.ciengine" /> }}; this view draws one arrow to the Git Repository Server for both of the first two, and [Containers](@/architecture/containers/overview.md) opens it into the Git repository and its built-in CI Workflow Engine. The toolkit gets CI artifacts through the providers, downloads files and packages over HTTP from the {{ <ref id="ctx.artifactory" /> }} and calls the `docker` or `podman` CLI of the {{ <ref id="ctr.containerruntime" /> }}.
