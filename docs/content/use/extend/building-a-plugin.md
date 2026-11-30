+++
title = "Building a plugin"
description = "Build a plugin with the plugin SDK: what a plugin is, the packages it uses, a minimal plugin, and how its sentences are described, quoted and given custom placeholders."
weight = 1
aliases = ["extend/concepts/", "extend/minimal-plugin/", "extend/sentences/", "extend/building-a-plugin/"]

[extra]
kind = "narrative"
audience = ["plugin-author", "developer"]
level = "detail"
+++

A plugin is a binary you build with the plugin SDK. It adds sentences that check an external system; Sauron starts it, reads its sentences and calls it when a step matches one.

A plugin lets a scenario check something Sauron does not know about: an external system that a CI workflow acted on. You write the plugin in Go with the plugin SDK, the operator declares the binary in the configuration, and the sentences it adds join Sauron's language. {{ <ref id="FEAT-05" /> }} shows what the operator sees.

{% <devlab.callout type="tip" title="Takeaways"> %}
- A plugin is a separate binary that adds sentences; it checks and does not act.
- Sauron reads its sentences and the schema of its settings first, and configures it only to run scenarios.
- Everything a plugin knows about a scenario arrives in the call, and it changes the scenario only through its response.
{% </devlab.callout> %}

## What you need

- The plugin SDK, the Go module `github.com/raitonbl/sauron/plugin-sdk`.
- A `sauron` binary, to declare the plugin in its configuration and run your scenarios.
- A configuration that names a repository and an engine, to declare the plugin in.

## What a plugin adds

A plugin adds sentences, and nothing else. A sentence is written as the scenario writes it, with placeholders for its values, such as `the greeting "{string}" should be polite`. Each one names the operation that checks it, and gives a description and an example.

- **Its sentences read `Then`.** A plugin checks, it does not act, so `sauron show vocabulary` always lists a plugin's sentences with the keyword `Then`, and the plugin's name as their source.
- **It is not a provider.** {{ <ref id="ADR-0004" /> }} records that a plugin runs out of process over gRPC and adds sentences.
- **It is not declared by the environment.** Only the configuration, or `--set`, declares a plugin.

## How Sauron starts and calls it

1. The operator declares the plugin under `plugins` in the configuration, with the `file` that holds your binary and, optionally, its `settings`.
2. When `run`, `validate`, `show vocabulary`, `export vocabulary` or a web app execution starts, Sauron launches every declared plugin and reads its sentences and the schema of its settings. It sends no setting yet.
3. `run` and `validate` check the settings against the schema; the vocabulary commands check none. {{ <ref id="ADR-0005" /> }} records this order.
4. Only `run` then configures the plugin, once, with the settings that passed. `validate` never configures one.
5. When a step matches one of your sentences, Sauron checks each value against its placeholder's type and calls the operation with the values, a snapshot of the scenario's values, its files by path and, when recorded, its Git ref and workflow run.
6. The operation answers with a response. An error in it fails the step; the changes to values, then to files, are applied in order before the step ends, so a later step reads what an earlier one set.
7. When the command ends, Sauron closes the plugin.

A plugin gets none of Sauron's environment: a value reaches it only as a setting. The lines an operation logs with the SDK's `extension.Logger(ctx)` carry the scenario's trace id, so Sauron writes them, masked, with its own and, in `run`, in that scenario's `logs.jsonl`; once the plugin serves, Sauron discards anything else it writes to its error output. When Sauron records traces, the spans the plugin ends are relayed through Sauron.

## Packages {#packages}

- **`plugin-sdk/extension`** is what a plugin's `main` and its operations use (`doc.go`, `extension.go`, `schema.go`, `values.go`, `options.go`, `server.go`, `service.go`, `diagnostics.go`, `http.go`, `logging.go`).
  - A plugin's `main` calls `extension.Serve(ctx, …)` with its `extension.Factory` and one `WithService` per service. `NewGRPCPlugin` serves in process, for tests.
  - The `Factory` declares the sentences (`Capabilities() []Capability`, static), the schema of its settings (`Schema() Schema`, static, required: an empty `Schema` takes no settings; [Settings schema](@/use/extend/plugin-contract.md#settings-schema)) and builds the `Extension` from the settings (`New`). The `Extension` holds the operations and `Close`, and no `Capabilities`.
  - Every operation has one signature, `extension.Operation`: a `Request` in, a `Response` out.
  - A `Capability`, returned by the `Factory`, declares a sentence (`Expression: expression.MustParse("…")`) and names its operation by its full gRPC path, so Sauron invokes that path and gRPC routes it. Its `Description` and `Example` are what `sauron show vocabulary` shows for the sentence ([Describing a sentence](@/use/extend/building-a-plugin.md#describing-a-sentence)).
  - `WithService` serves a Go type's operation methods by reflection. An operation is `func(ctx, Request) (Response, error)`, optionally with the sentence's values as parameters after the `Request`, converted by `step.Convert` (a text becomes a `Glob` or a `*regexp.Regexp` through the `TextUnmarshaler` rule). A parameter of a defined type takes a value of another type only from a string, and only when it or its pointer implements `encoding.TextUnmarshaler`; a basic type takes one of the same kind (`int64` to `int`). `Serve` refuses a sentence whose operation's parameters can't take its values (`expression.Accepts`), when the plugin starts, naming the sentence.
  - `Request.Input` carries the scenario's values as `*extension.Values` (a snapshot), the `GitRef` and the `Workflow`. An operation's `Set`/`Unset` on them, then its `Response.Changes`, travel back in order as changes; there is no other way to change Sauron's values.
  - `Request.Input.Files` (`*extension.Files`, a `step.Files`) carries the scenario's files by path, never their content, and its folder (`Dir`). An operation reads a file at its path, and writes one in `Dir` before naming it with `SetFile` (a path absolute or relative to `Dir`, and inside it); its `SetFile`/`UnsetFile`, then its `Response.FileChanges`, travel back in order, after the values' changes. Sauron removes the folder, and every file in it, once the scenario ends.
  - `SettingError` names a setting the Factory rejects; `HTTPClient` is an HTTP client that propagates the trace.
  - `extension.Logger(ctx)` (`logging.go`) is the logger an operation logs with: Sauron logs its lines with its own, carrying the `trace.id` and `span.id` of ctx's span (an operation's ctx holds the call's, which continues Sauron's trace whether or not the plugin's spans are relayed), so a line lands in its scenario's `logs.jsonl`. The ids are read once, from the ctx given to `Logger`. Every level from Debug up is written; Sauron drops what is below its `log.level`.
  - It re-exports the step types a plugin needs (`Glob`, `Table`, `DocString`, `Date`, `Size`).
- **`plugin-sdk/step`** is what a step works with: the value types (`Table` with `Read`, `Column`/`Row` and `ErrTable`, `DocString`, `Glob` with `ParseGlob`/`Match` and `ErrUnsupportedGlob`, `Date`, `Size` with `ParseSize`), `Assignable`/`Convert`/`Value`, and the run so far (`GitRef`, `Workflow`, `MergeRequest`, `Event*`, the `Values` interface with `Assign`/`Normalize`, `ErrNoValue`, `ErrKey` with `CheckKey`, and the `Files` interface with `ResolveFile`, `ErrNoFile`, `ErrOutsideDir`).
- **`plugin-sdk/step/expression`** is how a sentence is written: `Parse`/`MustParse` (errors wrap `ErrExpression`), `Expression{Text, Words, Parameters, Block}` (`NoBlock`, `TableBlock`, `DocStringBlock`), the parameter types and the Go type each delivers (`Names`, `GoType`), which of them may be quoted (`Quotable`, `Parameter.Quoted`, [Quoting](@/use/extend/building-a-plugin.md#quoting)), and `Accepts`. An unknown lowercase identifier parses as a custom placeholder (`Parameter{Name: <name>, Type: expression.Custom}`, with a nil `GoType`), and `CheckCustomName` is the rule for its name, which Sauron's configuration uses too ([Custom placeholders](@/use/extend/building-a-plugin.md#custom-placeholders)). Sauron and the plugins read sentences with the same lexer; cli builds its regular expressions from the `Words`, and a cli test checks every `expression.Names()` entry against its capture.
- **`plugin-sdk/pkg/watch`** waits: `Until(ctx, probe, opts...)` polls while the probe returns an `ErrNotYet` error (`NotYet(pending)`), until it returns a value or fails, or the ctx deadline passes (`ErrExpired`); a ctx with no deadline is refused. The first probe is immediate; the interval is a fixed 5s, unless `WithInterval(initial, max)` is given: it waits `initial`, then doubles the wait up to `max`. `Await`/`Check`/`NotYet` build on it.

## A minimal plugin {#a-minimal-plugin}

{% raw %}
One sentence, `the greeting "{string}" should be polite`, checked by one operation, with one required setting:

```go
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/raitonbl/sauron/plugin-sdk/extension"
	"github.com/raitonbl/sauron/plugin-sdk/step/expression"
)

const service = "acme.greeter.v1.GreeterService"

type factory struct{}

func (factory) Capabilities() []extension.Capability {
	return []extension.Capability{{
		Expression:  expression.MustParse(`the greeting "{string}" should be polite`),
		Operation:   "/" + service + "/GreetingShouldBePolite",
		Description: "Checks the greeting starts with the configured salutation.",
		Example:     `the greeting "Good morning, Ada" should be polite`,
	}}
}

func (factory) Schema() extension.Schema {
	return extension.Schema{
		"salutation": {Type: extension.TypeString, Required: true, Description: "How a polite greeting starts."},
	}
}

func (factory) New(_ context.Context, cfg extension.Configuration) (extension.Extension, error) {
	salutation, _ := cfg.Settings["salutation"].(string)
	if salutation == "" {
		return nil, &extension.SettingError{Key: "salutation", Err: errors.New("is empty")}
	}
	return &Greeter{salutation: salutation}, nil
}

type Greeter struct {
	salutation string
}

func (*Greeter) Close() error { return nil }

func (g *Greeter) GreetingShouldBePolite(_ context.Context, _ extension.Request, greeting string) (extension.Response, error) {
	if !strings.HasPrefix(greeting, g.salutation) {
		return extension.Response{Error: fmt.Errorf("%q does not start with %q", greeting, g.salutation)}, nil
	}
	return extension.Response{}, nil
}

func main() {
	if err := extension.Serve(context.Background(), factory{}, extension.WithService(service, (*Greeter)(nil))); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
```

- The sentences are the `Factory`'s `Capabilities`: static, the same whatever the settings, so Sauron reads them before it sends any. `New` receives the settings only when Sauron runs scenarios (`Configure`).
- The `Schema` declares `salutation` a required string, so Sauron refuses settings without it, or with it of another type, before it calls `Configure`. Required means present, so an empty `salutation` passes that check, and `New` refuses it with its own `SettingError`: every greeting starts with the empty string.
- `WithService` serves `GreetingShouldBePolite` as the RPC `/acme.greeter.v1.GreeterService/GreetingShouldBePolite`, the path the `Capability` names; the `{string}` value arrives as the `greeting` parameter.
- `Serve` checks every capability against the services when the plugin starts: one whose operation's parameters cannot take its sentence's values (`expression.Accepts`) makes it return at once, naming the sentence. A `Schema` that breaks its rules ([Settings schema](@/use/extend/plugin-contract.md#settings-schema)) does the same.
- A check that does not hold returns its failure in `Response.Error`, which fails the step.
- Built with `go build`, the binary is declared in Sauron's configuration:

  ```yaml
  apiVersion: sauron.raitonbl.github.io/v1alpha1
  kind: Configuration
  spec:
    plugins:
      greeter:
        file: greeter
        settings:
          salutation: Good morning
  ```
{% endraw %}

The sentence passes when the greeting starts with the configured salutation. It is the plugin that {{ <ref id="FEAT-05" /> }} shows from the operator's side.

### Declare it

Put the binary where `file` points: a `file` that is not absolute is relative to `<home>/plugin/`. Put `plugins` under the `spec` of your configuration, beside its `repository` and `engines`, then write a scenario with the sentence:

```gherkin
Feature: Greetings

  Scenario: A greeting is polite
    Then the greeting "Good morning, Ada" should be polite
```

### Check it

`sauron show vocabulary --format yaml` lists the sentence with the description and the example you gave it, the plugin's name as its source, and its placeholder as a parameter. This is its entry under `spec.sentences`:

```yaml
    - keyword: Then
      text: the greeting "{string}" should be polite
      description: Checks the greeting starts with the configured salutation.
      example: the greeting "Good morning, Ada" should be polite
      source: greeter
      parameters:
        - name: string
          type: string
```

`sauron validate greeting.feature` launches the plugin, checks its settings against the schema and gives the file its verdict:

```
OK
```

Without `salutation` under `settings`, it fails before it reads any feature file:

```
Error: start: plugin "greeter": settings: salutation: is required
```

### Run it

`sauron run greeting.feature <report-dir>` configures the plugin with `salutation` and calls the operation for the step. A greeting that does not start with `Good morning` fails the step with the error the operation returns.

The settings a plugin takes, their types, sensitive settings, the `SAURON_PLUGIN_*` variables and the check Sauron makes on them are under [Settings schema](@/use/extend/plugin-contract.md#settings-schema).

## Describing a sentence {#describing-a-sentence}

- `Description` says what the sentence checks, in a sentence or two.
- `Example` is a step that matches the sentence, as written in a scenario without its keyword; a block sentence's example ends with the colon, and its block follows on the next lines, indented by two spaces.
- Both are optional on the wire (fields 3 and 4 of the proto `Expression`), but without them the sentence shows empty in `sauron show vocabulary`.
- A plugin's sentences are always listed with the keyword `Then`: a plugin checks, it does not act.

## Quoting {#quoting}

The sentence decides whether a value is written between quotes, not its type:

```go
expression.MustParse(`the image "{string}" should be at most {size}`) // the image "alpine" should be at most 512MiB
expression.MustParse(`the tag {string} is pushed`)                    // the tag v1.2.0 is pushed
```

- **Quotes directly around a placeholder** belong to it: `Parse` strips them from the `Words` and sets `Parameter.Quoted`. A quote on one side only, or away from a placeholder, stays in the words, and a backslash escapes nothing in a declaration. A quote that closes one placeholder cannot open the next.
- **Only the text types may be quoted:** `{string}`, `{url}`, `{glob}`, `{regexp}` and `{[]string}` (`Quotable`). `"{int}"`, `"{duration}"`, `"{bool}"`, `"{status}"`, `"{enum:…}"`, `"{size}"`, `"{[]int}"` and the like fail `Parse` with `cannot be quoted`.
- **A custom placeholder** may be written either way; Sauron, which knows its type, refuses a quoted one whose type is not text.
- **The pattern on the wire** is the declaration as written, quotes included, and Sauron parses it with the same `Parse`, so no field carries `Quoted`.

## Custom placeholders {#custom-placeholders}

A sentence may name a placeholder type the plugin does not define, such as `{environment}`: Sauron's configuration defines it (`spec.types`, see the CLI's [configuration](@/use/configuration.md#configuration)), which the plugin process cannot see.

```go
extension.Capability{
	Expression:  expression.MustParse(`the service is deployed to {environment}`),
	Operation:   "/" + service + "/ServiceIsDeployedTo",
	Description: "Checks the service's last deployment went to the environment.",
	Example:     "the service is deployed to staging",
}

func (d *Deployer) ServiceIsDeployedTo(ctx context.Context, _ extension.Request, environment string) (extension.Response, error)
```

- **The name** is a lowercase identifier (`[a-z][a-z0-9_]*`) that is no built-in placeholder or block (`CheckCustomName`). `{Name}`, `{my-type}` and `{enum}` stay "unknown placeholder" errors.
- **The operation's parameter** must take the value of `{string}`, `{int}`, `{float}` or `{bool}` (a string, int64, float64 or bool, under the `step.Convert` rules), since only Sauron knows which; `Accepts`, and so `Serve`, refuses one that takes none of them, such as a `time.Duration`, a `[]string` or a named string without `UnmarshalText`.
- **What arrives** is the base value, already checked against the type: an invalid value fails the step before the operation is called.
- **Sauron resolves the name** when it launches the plugin, before it configures it; a name the configuration does not define fails the start, and `sauron validate`, naming the plugin and the sentence.

The operator defines `{environment}` under `types`:

```yaml
spec:
  types:
    environment:
      type: string
      enum: [dev, staging, prod]
      description: Where a service is deployed.
```

A scenario then writes `Then the service is deployed to staging`. {{ <ref id="ADR-0019" /> }} records why custom types come only from the configuration.

## What you get

A binary that you build once, and that an operator declares under `plugins`. Its sentences are in `sauron show vocabulary`, and a scenario uses them like any other. [Sauron plugin](@/architecture/containers/sauron-plugin/_index.md) shows the plugin in the architecture, and [Serving a plugin call](@/architecture/containers/sauron-plugin/serving-a-plugin-call.md) follows one operation from the matching step to the applied response.

The schema of a plugin's settings, the protocol call by call and how the SDK is versioned are on [The plugin contract](@/use/extend/plugin-contract.md).
