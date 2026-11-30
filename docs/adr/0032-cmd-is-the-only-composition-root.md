# ADR-0032: The command layer is the only composition root, and every package offers one Fx entry point

Status: Accepted · Date: 2026-11-29 · Importance: CRITICAL

## Decision

- **The command layer is the only composition root.** It composes every command's graph and, for each execution, that execution's graph, with one graph builder: fx resolves lazily, so the graph holds what any command may need, and the builder's options carry only what cannot coexist or must be built (the plugins' mode, the process's step groups, and the server's pieces, whose runner replaces the plan runner and whose scheduler is built first). No command has a graph of its own. Every package that provides to a graph exposes one Fx entry point, its name now singular, which takes options only where its graph has variants. The use-case package's entry point provides only that package's products, the use cases and the API event encoder; the command layer adds every other package's.
- **Variants are options of the entry point.** A package whose graph has variants takes them as options of its one entry point. The plugin package has a configure option and a without-settings option, and telemetry has a tracing option. The application's base graph takes a tracing option and the process's pools the same way, and never a command's graph: the command layer, which creates the application, adds that graph to it. No type exists to switch behaviour through the graph: no typed flag is supplied to the graph and read as an optional dependency. Tracing is switched on where a scenario run is executed (the `run` command and each server execution), not in the graph. The error output is a named dependency.
- **The event encoder is always provided,** no longer a mode: `sauron run` may publish API events.
- **fx resolves lazily, and a test proves it:** a `validate` graph never builds the run use case's dependencies.
- **The command layer's tests build the application's own base graph,** not a copy of it.
- **Where fx sits.** Outside each package's Fx file and the command layer, production code uses fx only to declare parameter structs. These sit beside their consumer, anonymous unless a test or a second function names them; forbidigo enforces it. Every lifecycle hook is appended in the package's Fx file by an unexported provider. The provider builds the value with its plain constructor, appends a named hook and returns the value. A type that exists only for fx lives in its package's Fx file. A named dependency is taken by a struct tag, never by positional parameter tags. The redundant options wrapper is gone.
- **The command handlers** add their options in one order. The vocabulary format is checked only when the command starts and by the encoder. The per-execution graph's file is named after what it builds.

## Reason

- Composition had two owners: the use-case package registered the integration, the plugins and tracing, while the command layer added the service packages and one use case constructor. The same wiring was written twice, the `run` graph that shipped was not the one tested, and two rule sentences disagreed.
- The singular entry-point name is the one the request for this work used.
- Four optional graph keys changed behaviour by their presence, silently when forgotten. The error output was an unnamed graph key, a writer type that three packages treated as the error output.
- `sauron run` may publish API events, so the encoder stopped being a mode. "The use-case package provides only use cases" means nothing from other packages, while the encoder is that package's own code.
- With the command layer composing every graph, a `validate` graph no longer fails to resolve the run use case by construction, so the lazy resolution needed a test before the change.
- Six graph functions, one per command and two shared, repeated what lazy resolution already gives: each added only providers fx would not build unless asked. The variants that matter are the plugins' mode, the step groups and the server's runner, which cannot coexist with the plan runner. The command layer's tests built hand-made copies of the base graph, so the base graph a command ships was not the one its tests built.
- "Anonymous fx structs, never named" was broken twice, each time because a test or a second function named the type.
- Small inconsistencies: a redundant options wrapper, fx-only types outside the Fx file, named dependencies asked for two ways. The handlers' option order differed, the vocabulary format was checked three times, and a file kept an old name.

## Consequences

- Only the command layer names the service packages' implementations (golangci-lint's import rules). Fx used outside a package's Fx file and the command layer is refused by forbidigo. A graph test proves each command's graph builds only what it uses.
- Published: the layering record [ADR-0008](https://raitonbl.github.io/sauron/architecture/containers/sauron-cli/design-decisions/#adr-0008).
