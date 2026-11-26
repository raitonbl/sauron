+++
title = "CLI integration"
description = "Code map for contributors: the CLI's language and what carries it out, from the core sentences and the catalog to the runtime that runs a step, the contracts, the providers and the toolkit."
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
technology = "Go, internal/integration"
does = "Every built-in sentence, declared once in the core table with its expression, keyword, description, example, table columns, whether it is Git-only and the method it calls on the scenario's driver or toolkit; the decoders of its tables."
source = "cli/README.md#integration-internalintegration"

[[extra.elements]]
id = "cmp.int.catalog"
name = "Catalog"
type = "Component"
technology = "Go, internal/integration"
does = "The one catalog of sentences, core and plugins', read by run, validate and vocabulary. Compiles each definition against the run's types, rejects a text declared twice, marks what the engine cannot carry out, checks a step's literal values and binds every definition for a scenario."
source = "cli/README.md#integration-internalintegration"

[[extra.elements]]
id = "cmp.int.initializer"
name = "Scenario initializer"
type = "Component"
technology = "Go, godog, internal/integration"
does = "Implements service.ScenarioInitializer. Gives each scenario its State, its folder, a binder, a driver and a toolkit, binds every sentence, reports the engine facts as steps change them, and registers the driver's and the toolkit's cleanup."
source = "cli/README.md#integration-internalintegration"

[[extra.elements]]
id = "cmp.int.runtime"
name = "Runtime"
type = "Component"
technology = "Go, internal/integration/runtime"
does = "How a step runs, with nothing service-specific: the registry of placeholder types, a sentence's compiled declaration, the binder that fills, converts and invokes, the dynamic values' resolver and the scenario's State."
source = "cli/README.md#integration-internalintegration"

[[extra.elements]]
id = "cmp.int.contracts"
name = "Contracts"
type = "Component"
technology = "Go, internal/integration/service"
does = "What a provider and a tool implement: Repository, Engine and GitEngine, the roles of the State each sees, the status model, the table schemas and the toolkit's contracts. A contract method sets no timeout of its own."
source = "cli/README.md#contracts-internalintegrationservice"

[[extra.elements]]
id = "cmp.int.lifecycle"
name = "Service building blocks"
type = "Component"
technology = "Go, service/lifecycle, service/expect"
does = "The rules every built-in provider shares: the worktree behind the repository sentences, locating the workflow run a step refers to, a scenario's undo stack, and every workflow and job expectation."
source = "cli/README.md#service-building-blocks-internalintegrationservicelifecycle-serviceexpect"

[[extra.elements]]
id = "cmp.int.providers"
name = "Built-in providers"
type = "Component"
technology = "Go, builtin, builtin/gitlab, builtin/github, builtin/argo"
does = "The driver factory and each scenario's Driver: the Git host's provider for both repository and engine when the engine is its own CI, or its Repository paired with Argo Workflows. Compiled in and run in process."
source = "cli/README.md#integration-internalintegration"

[[extra.elements]]
id = "cmp.int.toolkit"
name = "Toolkit"
type = "Component"
technology = "Go, builtin and its tool packages, service/workspace"
does = "The built-in tool steps, built per scenario on its workspace, State and driver: downloads, checksums, archives, CI artifacts, files, packages, images, local programs and containers."
source = "cli/README.md#integration-internalintegration"
+++

{{ <diagram src="c3-cli-integration" alt="Inside the Sauron CLI: the scenario initializer binds every sentence with the catalog, gives each scenario a State and a binder from the runtime, gets its driver from the built-in providers and builds its toolkit. The catalog reads the core sentences and compiles them against the runtime's types; the core sentences name methods of the contracts. The runtime invokes a step's method on the driver or the toolkit. The providers implement Repository, Engine and GitEngine, build on the service building blocks, call the API of the Git Repository Server for the Git repository and its built-in engine, and call the Argo Server's API of the CI Workflow Engine. The toolkit implements the toolkit's contracts, fetches CI artifacts through the providers, downloads and checks files and packages from Artifactory, reads image manifests and configs there, and runs, starts and removes containers with the container runtime." /> }}

{% <takeaways> %}
- A sentence is declared once, in the core table or by a plugin, and the catalog is the one place every command reads them from.
- The runtime runs any step the same way; what is service-specific sits behind the contracts.
- A scenario gets its own State, folder, driver and toolkit, and its cleanup runs whatever its outcome.
{% </takeaways> %}

## Legend

Each box inside the dashed boundary is a component of {{ <ref id="ctr.cli" /> }}. The external systems are those of [System context](@/architecture/context.md), by role, and the container runtime is a container of Sauron in [Containers](@/architecture/containers.md). An arrow reads from its tail to its head.

## Relationships

| From | To | What |
|---|---|---|
| {{ <ref id="cmp.int.initializer" /> }} | {{ <ref id="cmp.int.catalog" /> }} | `Catalog.Bind` with the scenario's `Scope{Driver, Tools, Shared}` |
| {{ <ref id="cmp.int.initializer" /> }} | {{ <ref id="cmp.int.providers" /> }}, {{ <ref id="cmp.int.toolkit" /> }} | One `builtin.Driver` from the `builtin.DriverFactory`, and the scenario's `Toolkit` |
| {{ <ref id="cmp.int.catalog" /> }} | {{ <ref id="cmp.int.vocabulary" /> }}, {{ <ref id="cmp.host.registry" /> }} | Its sources: `coreSource` and the plugins' registry, core first, then plugins by name |
| {{ <ref id="cmp.int.catalog" /> }} | {{ <ref id="cmp.int.runtime" /> }} | `runtime.Declare` against the run's `runtime.Types` |
| {{ <ref id="cmp.int.runtime" /> }} | {{ <ref id="cmp.int.providers" /> }}, {{ <ref id="cmp.int.toolkit" /> }} | The binder's `Invoker`: `runtime.Method` of the driver or the toolkit |
| {{ <ref id="cmp.int.providers" /> }} | {{ <ref id="cmp.int.lifecycle" /> }} | `lifecycle.Worktree`, `lifecycle.Runs`, `lifecycle.Undo`, `expect.Expectations` |
| {{ <ref id="cmp.int.toolkit" /> }} | {{ <ref id="cmp.int.providers" /> }} | CI artifacts through `service.ArtifactSource`, which the driver embeds |
| {{ <ref id="cmp.int.providers" /> }} | {{ <ref id="ctx.gitserver" /> }}, {{ <ref id="ctx.ciengine" /> }} | The provider's client over the graph's HTTP client: GitHub's or GitLab's API for the repository and its own CI; Argo through its REST API |
| {{ <ref id="cmp.int.toolkit" /> }} | {{ <ref id="ctx.artifactory" /> }}, {{ <ref id="ctr.containerruntime" /> }} | HTTP downloads from file servers and registries; the `docker` or `podman` CLI |

## Notes

**The repository's own CI shares its host.** The GitLab and GitHub providers' `CI` embeds their `Repository` and uses the same client, so this view draws one arrow to the Git Repository Server for both; [Containers](@/architecture/containers.md) opens it into the Git repository and its built-in CI Workflow Engine. The arrow to the CI Workflow Engine is Argo Workflows, the standalone engine.

**A scenario is bound, then run.** The initializer ([initializer.go](https://github.com/Delfimarime/sauron/blob/main/cli/internal/integration/initializer.go)) gives each scenario a sealed State, its folder in its feature file's, a binder and a driver, then binds every sentence. Its After hooks call `Driver.Cleanup`, then `Toolkit.Cleanup`, then remove the folder.

**One switch per kind.** The driver factory ([driver.go](https://github.com/Delfimarime/sauron/blob/main/cli/internal/integration/builtin/driver.go)) builds the Git host's client from the repository kind and the engine from the engine kind; an unknown kind is an error, and no kind falls back to another.

**Providers and tools never import each other.** The tools are flat packages under [builtin](https://github.com/Delfimarime/sauron/tree/main/cli/internal/integration/builtin); [toolkit.go](https://github.com/Delfimarime/sauron/blob/main/cli/internal/integration/builtin/toolkit.go) joins them through consumer-side interfaces.

{% <deep title="Where this comes from"> %}
The CLI README's [Contracts](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#contracts-internalintegrationservice), [Service building blocks](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#service-building-blocks-internalintegrationservicelifecycle-serviceexpect) and [Integration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#integration-internalintegration); the packages [internal/integration](https://github.com/Delfimarime/sauron/tree/main/cli/internal/integration), [runtime](https://github.com/Delfimarime/sauron/tree/main/cli/internal/integration/runtime) and [service](https://github.com/Delfimarime/sauron/tree/main/cli/internal/integration/service).
{% </deep> %}

## Zoom

[A step](@/architecture/runtime/a-step.md) follows one step through the runtime and a provider.
