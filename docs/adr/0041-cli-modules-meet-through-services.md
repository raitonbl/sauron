# ADR-0041: The CLI's modules meet only through each other's services

Status: Proposed · Date: 2026-12-02 · Importance: CRITICAL

## Context

- ADR-0008 layers the CLI as commands, use cases, a service layer and the integration. Each layer is one slice across the whole CLI, so running executions, reading collections and serving the web API share one use-case layer and one service layer.
- Projects arrive as a domain of their own: finding, adding, removing and reading local and Git projects. They do not fit one slice of the run logic, and they must work with executions in both directions: an execution reads a project's files, and a project cannot be removed while one of its executions runs.
- ADR-0032 makes the command layer the only composition root, and ADR-0027 keeps the scheduler and the runner apart behind one run call. Both must still hold.
- The web API has one contract, a checked OpenAPI document (ADR-0039), and the management console's pages join projects with their executions.

## Decision

- **Four modules, each with its own services and use cases.** App is the base graph every command shares. Project finds, adds, removes and reads projects. Execution schedules, runs, validates and stores executions, and holds the vocabulary and the plugins it runs with. Console is the management console: the HTTP API and the embedded web app, and it joins the other modules for its pages. The layers of ADR-0008 now hold inside each module.
- **The command layer stays the only composition root.** Each module offers one Fx entry point that provides its own products only, and never composes another module.
- **A module calls another only through that module's services.** No module calls another module's use cases; those are called by the adapters (the commands and the console's HTTP API) and, within a module, by its own use cases.
- **HTTP lives only in the console.** No other module serves a route or knows an HTTP status.
- **Project depends on execution, never the reverse.** Execution declares what it needs from a project, its metadata and a read-only tree of its files at the pinned commit or folder, and project provides it. Parsing and validating feature files stay in execution; when project checks a scope, it asks execution's services.
- **Removing a project and starting one of its executions are serialised.** The check that none of its executions runs (see ADR-0038) and the removal run under the same per-project lock that execution holds from resolving a project to registering an execution, so the check and the removal cannot race. What project provides to execution never calls back into execution, so the lock cannot deadlock.
- **The import rules are enforced by golangci-lint's depguard.**

[Architecture of the CLI](https://raitonbl.github.io/sauron/concepts/architecture/sauron-cli/) states the outcome.

## Alternatives considered

**Modules that compose the modules they depend on:** composition would have two owners again, which ADR-0032 removed.

**Calling another module's use cases:** the request validation would run twice, and a module would be coupled to the errors of the HTTP API.

**An HTTP adapter per module:** two route sets and two sources for one API contract, which ADR-0039 keeps single.

**Execution depending on project:** removing a project must know about running executions, so project must reach execution, and the reverse dependency would make an import cycle.

**Checking for running executions in the console before removing:** an execution can start between the check and the removal.

**Feature parsing owned by project:** the runner's parsed types would cross the seam between the modules, and project would import the Gherkin parser.

## Consequences

- Each module can change inside without touching another, as long as its services keep their contract; the console is the one place that joins modules for a page.
- Execution never imports project, and no module imports another's use cases or HTTP code: golangci-lint's depguard refuses it. Only the command layer composes the modules' Fx entry points (ADR-0032), and the scheduler and the runner stay apart inside execution (ADR-0027).
- Removing a project and starting one of its executions are serialised per project, so a removal never deletes the files of a running execution; tests of the removal while an execution starts prove it.
- What project provides to execution is a read-only tree, so execution cannot change a project's files.
- Published: [Architecture of the CLI](https://raitonbl.github.io/sauron/concepts/architecture/sauron-cli/) and [Running a collection](https://raitonbl.github.io/sauron/concepts/architecture/sauron-cli/running-a-collection/).
- Related: ADR-0008 (refined), ADR-0027, ADR-0032, ADR-0038, ADR-0039.
