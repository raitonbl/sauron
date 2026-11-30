# ADR-0032: `cmd` is the only composition root, and every package offers one `NewFxOption`

Status: Accepted · Date: 2026-11-29 · Importance: CRITICAL

## Decision

- **`cmd` is the only composition root.** `internal/cmd/fx.go` composes every graph (`catalogGraph`, `scenarioGraph`, `runGraph`, `validateGraph`, `vocabularyGraph`, `serverGraph`), and `executionRunner.graph` each execution's. Every package that provides to a graph exposes one `NewFxOption() fx.Option`, renamed from `NewFxOptions`. `usecase.NewFxOption()` provides only its own package's products, the use cases and the API event encoder; `cmd` adds every other package's option.
- **Optional keys have one door each.** A package's `NewFxOption` supplies no optional key; each optional key has one exported `With…` option, added only by `cmd`. The closed list is `app.WithGlobalPool`, `telemetry.WithTracing`, `plugin.WithoutSettings` and `plugin.WithConfigure`. The error output's `zapcore.WriteSyncer` carries the tag `name:"stderr"`.
- **The event encoder is always provided,** no longer a mode: `sauron run` may publish API events.
- **fx resolves lazily, and a test proves it:** `TestNewFxOptionResolvesLazily` shows that a `validate` graph never builds the run use case's dependencies.
- **Where fx types sit.** An `fx.In` struct sits beside its consumer, anonymous unless a test or a second function names it. A type that exists only for fx lives in its package's `fx.go`; a named dependency is taken by a struct tag, never by positional `fx.ParamTags`. The redundant `fx.Options` wrapper is gone.
- **`cmd`'s handlers** add their options in one order; the vocabulary format is checked in `RunE` and by `Encode` only; the per-execution graph's file is `cmd_root_execution_runner.go`.

## Reason

- Composition had two owners: `usecase` registered the integration, the plugins and tracing, while `cmd` added the service packages and one use case constructor. The same wiring was written twice, the `run` graph that shipped was not the one tested, and two rule sentences disagreed.
- `NewFxOption` is the name the request for this work used.
- Four optional graph keys changed behaviour by their presence, silently when forgotten, and `zapcore.WriteSyncer` was an unnamed key that three packages treated as the error output.
- `sauron run` may publish API events, so the encoder stopped being a mode; and "`usecase` provides only use cases" means nothing from other packages, while the encoder is `usecase`'s own code.
- With `cmd` composing every graph, a `validate` graph no longer fails to resolve the run use case by construction, so the lazy resolution needed a test before the change.
- "Anonymous fx structs, never named" was broken twice, each time because a test or a second function named the type.
- Small inconsistencies: a redundant `fx.Options`, fx-only types outside `fx.go`, named dependencies asked for two ways; the handlers' option order differed, the vocabulary format was checked three times, and a file kept an old name.

## Consequences

- Rule: [cli/CONSTITUTION.md](../../cli/CONSTITUTION.md), pillars IV (fx types) and V (wiring); depguard `serviceimplementations`.
- Fact: [cli/README.md, Entry point and wiring](../../cli/README.md#entry-point-and-wiring); [ARCHITECTURE.md](../../ARCHITECTURE.md), "Inside the CLI".
- Site: the layering record [ADR-0008](https://raitonbl.github.io/sauron/architecture/containers/sauron-cli/design-decisions/#adr-0008).
