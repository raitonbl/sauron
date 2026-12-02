+++
title = "Plugin SDK"
description = "The packages of the plugin SDK, and how a plugin describes its sentences, quotes their values and declares custom placeholders."
weight = 80

[extra]
kind = "reference"
audience = ["plugin-author", "developer"]
+++

This page lists what each package of the plugin SDK offers a plugin, then how a plugin describes a sentence, quotes its values and declares a custom placeholder.

## Packages {#packages}

- **`plugin-sdk/extension`** is what a plugin's `main` and its operations use (`doc.go`, `extension.go`, `schema.go`, `values.go`, `options.go`, `server.go`, `service.go`, `diagnostics.go`, `http.go`, `logging.go`).
  - A plugin's `main` calls `extension.Serve(ctx, …)` with its `extension.Factory` and one `WithService` per service. `NewGRPCPlugin` serves in process, for tests.
  - The `Factory` declares the sentences (`Capabilities() []Capability`, static), the schema of its settings (`Schema() Schema`, static, required: an empty `Schema` takes no settings; [Settings schema](@/reference/plugin-contract.md#settings-schema)) says who the plugin is (`Metadata() Metadata`, static: `Name` and `Version` required, `Description` and `Kind` optional; `Kind` is free text, such as `package`, `image` or `notification`, which the web app shows) and builds the `Extension` from the settings (`New`). The `Extension` holds the operations and `Close`, and no `Capabilities`.
  - Every operation has one signature, `extension.Operation`: a `Request` in, a `Response` out.
  - A `Capability`, returned by the `Factory`, declares a sentence (`Expression: expression.MustParse("…")`) and names its operation by its full gRPC path, so Sauron invokes that path and gRPC routes it. Its `Description` and `Example` are what `sauron show vocabulary` shows for the sentence ([Describing a sentence](@/reference/plugin-sdk.md#describing-a-sentence)).
  - `WithService` serves a Go type's operation methods by reflection. An operation is `func(ctx, Request) (Response, error)`, optionally with the sentence's values as parameters after the `Request`, converted by `step.Convert` (a text becomes a `Glob` or a `*regexp.Regexp` through the `TextUnmarshaler` rule). A parameter of a defined type takes a value of another type only from a string, and only when it or its pointer implements `encoding.TextUnmarshaler`; a basic type takes one of the same kind (`int64` to `int`). `Serve` refuses a sentence whose operation's parameters can't take its values (`expression.Accepts`), when the plugin starts, naming the sentence.
  - A check that fails on a mismatch returns a `*step.MismatchError` as its `Response.Error`: `Expected` and `Actual` say what it expected and what it found, and its `Err` is the message, built from the two when it is nil. `errors.Is` and `errors.As` see through it to `Err`. Any other failure is a plain error.
  - `Request.Input` carries the scenario's values as `*extension.Values` (a snapshot), the `GitRef` and the `Workflow`. An operation's `Set`/`Unset` on them, then its `Response.Changes`, travel back in order as changes; there is no other way to change Sauron's values.
  - `Request.Input.Files` (`*extension.Files`, a `step.Files`) carries the scenario's files by path, never their content, and its folder (`Dir`). An operation reads a file at its path, and writes one in `Dir` before naming it with `SetFile` (a path absolute or relative to `Dir`, and inside it); its `SetFile`/`UnsetFile`, then its `Response.FileChanges`, travel back in order, after the values' changes. Sauron removes the folder, and every file in it, once the scenario ends.
  - `SettingError` names a setting the Factory rejects; `HTTPClient` is an HTTP client that propagates the trace.
  - `extension.Logger(ctx)` (`logging.go`) is the logger an operation logs with: Sauron logs its lines with its own, carrying the `trace.id` and `span.id` of ctx's span (an operation's ctx holds the call's, which continues Sauron's trace whether or not the plugin's spans are relayed), so a line lands in its scenario's `logs.jsonl`. The ids are read once, from the ctx given to `Logger`. Every level from Debug up is written; Sauron drops what is below its `log.level`.
  - It re-exports the step types a plugin needs (`Glob`, `Table`, `DocString`, `Date`, `Size`).
- **`plugin-sdk/step`** is what a step works with: the value types (`Table` with `Read`, `Column`/`Row` and `ErrTable`, `DocString`, `Glob` with `ParseGlob`/`Match` and `ErrUnsupportedGlob`, `Date`, `Size` with `ParseSize`), `Assignable`/`Convert`/`Value`, and the run so far (`GitRef`, `Workflow`, `MergeRequest`, `Event*`, the `Values` interface with `Assign`/`Normalize`, `ErrNoValue`, `ErrKey` with `CheckKey`, and the `Files` interface with `ResolveFile`, `ErrNoFile`, `ErrOutsideDir`).
- **`plugin-sdk/step/expression`** is how a sentence is written: `Parse`/`MustParse` (errors wrap `ErrExpression`), `Expression{Text, Words, Parameters, Block}` (`NoBlock`, `TableBlock`, `DocStringBlock`), the parameter types and the Go type each delivers (`Names`, `GoType`), which of them may be quoted (`Quotable`, `Parameter.Quoted`, [Quoting](@/reference/plugin-sdk.md#quoting)), and `Accepts`. An unknown lowercase identifier parses as a custom placeholder (`Parameter{Name: <name>, Type: expression.Custom}`, with a nil `GoType`), and `CheckCustomName` is the rule for its name, which Sauron's configuration uses too ([Custom placeholders](@/reference/plugin-sdk.md#custom-placeholders)). Sauron and the plugins read sentences with the same lexer; cli builds its regular expressions from the `Words`, and a cli test checks every `expression.Names()` entry against its capture.
- **`plugin-sdk/pkg/watch`** waits: `Until(ctx, probe, opts...)` polls while the probe returns an `ErrNotYet` error (`NotYet(pending)`), until it returns a value or fails, or the ctx deadline passes (`ErrExpired`); a ctx with no deadline is refused. The first probe is immediate; the interval is a fixed 5s, unless `WithInterval(initial, max)` is given: it waits `initial`, then doubles the wait up to `max`. `Await`/`Check`/`NotYet` build on it.
  - `extension.WatchProgress(waitingFor)` is a `watch` option: at each check of a wait that keeps waiting, it logs a progress line, at debug, with `Logger(ctx)`: `Waiting for <waitingFor>: <what the check still waits for>`, and the check's number. Sauron shows the latest on the running step ([Spans and log lines](@/reference/plugin-contract.md#spans-and-log-lines)); `ProgressKey` and `AttemptKey` name the line's two attributes.

## Describing a sentence {#describing-a-sentence}

- `Description` says what the sentence checks, in a sentence or two.
- `Example` is a step that matches the sentence, as written in a scenario without its keyword; a block sentence's example ends with the colon, and its block follows on the next lines, indented by two spaces.
- Both are optional on the wire (fields 3 and 4 of the proto `Expression`), but without them the sentence shows empty in `sauron show vocabulary`.
- The keyword a plugin's sentences are listed with, and why, is in [What a plugin adds](@/concepts/plugins.md#what-a-plugin-adds).

## Quoting {#quoting}

The sentence decides whether a value is written between quotes, not its type:

```go
expression.MustParse(`the image "{string}" should be at most {size}`) // the image "alpine" should be at most 512MiB
expression.MustParse(`the tag {string} is pushed`)                    // the tag v1.2.0 is pushed
```

- **Quotes directly around a placeholder** belong to it: `Parse` strips them from the `Words` and sets `Parameter.Quoted`. A quote on one side only, or away from a placeholder, stays in the words, and a backslash escapes nothing in a declaration. A quote that closes one placeholder cannot open the next.
- **Only the text types may be quoted** (`Quotable`; **Quoting** under [The language](@/reference/language.md#the-language) lists them): `"{int}"`, `"{duration}"`, `"{bool}"`, `"{status}"`, `"{enum:…}"`, `"{size}"`, `"{[]int}"` and the like fail `Parse` with `cannot be quoted`.
- **A custom placeholder** may be written either way; Sauron, which knows its type, refuses a quoted one whose type is not text.
- **The pattern on the wire** is the declaration as written, quotes included, and Sauron parses it with the same `Parse`, so no field carries `Quoted`.

## Custom placeholders {#custom-placeholders}

A sentence may name a placeholder type the plugin does not define, such as `{environment}`: Sauron's configuration or a project's index defines it (`spec.types`, see the CLI's [configuration](@/reference/configuration.md#types) and [index](@/reference/configuration.md#index-file)), which the plugin process cannot see.

```go
extension.Capability{
	Expression:  expression.MustParse(`the service is deployed to {environment}`),
	Operation:   "/" + service + "/ServiceIsDeployedTo",
	Description: "Checks the service's last deployment went to the environment.",
	Example:     "the service is deployed to staging",
}

func (d *Deployer) ServiceIsDeployedTo(ctx context.Context, _ extension.Request, environment string) (extension.Response, error)
```

- **The name** follows the rule for names under [types](@/reference/configuration.md#types) (`CheckCustomName`). `{Name}`, `{my-type}` and `{enum}` stay "unknown placeholder" errors.
- **The operation's parameter** must take the value of `{string}`, `{int}`, `{float}` or `{bool}` (a string, int64, float64 or bool, under the `step.Convert` rules), since only Sauron knows which; `Accepts`, and so `Serve`, refuses one that takes none of them, such as a `time.Duration`, a `[]string` or a named string without `UnmarshalText`.
- **What arrives** is the base value, a string, an int64, a float64 or a bool, checked against the type as [Custom placeholders](@/reference/language.md#custom-placeholders) says before the operation is called.
- **Sauron resolves the name** for each project, not when it launches the plugin: the project's type wins over the configuration's. A name no configuration defines is listed as "type defined per project", and validating or running a project whose index and configuration both lack it fails as a whole, even if no step uses that sentence, naming the sentence and the type.

The operator defines `{environment}` under `types`:

```yaml
spec:
  types:
    environment:
      type: string
      enum: [dev, staging, prod]
      description: Where a service is deployed.
```

A scenario then writes `Then the service is deployed to staging`. {{ <ref id="ADR-0019" /> }} records why custom types come from the configuration and from a project.

## What's next

- [Build a plugin](@/tutorials/build-a-plugin.md), a tutorial.
- [Plugin contract](@/reference/plugin-contract.md), what Sauron and a plugin agree on.
