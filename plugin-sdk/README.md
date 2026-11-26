# Sauron plugin SDK

`github.com/delfimarime/sauron/plugin-sdk` is what a plugin author imports to write an extension, and what Sauron and a plugin agree on. What Sauron is, the other modules and the glossary are in the root [README](../README.md); the rules this module follows are in [CONSTITUTION.md](CONSTITUTION.md), on top of the root [CONSTITUTION](../CONSTITUTION.md).

An external extension is configured the way Terraform configures a provider. The plugin's side is this module; Sauron's side is `cli/internal/integration/plugin` ([cli/README.md](../cli/README.md#plugins-internalintegrationplugin)), and how a user declares a plugin is in its [configuration](../cli/README.md#configuration) (`plugins`).

## Packages

Laid out by context:

- `api/sauron/extension/v1/` (with `buf.yaml`, `buf.gen.yaml` at the module root) is the wire spec;
- `extension`, `step`, `step/expression` and `protocol` (with the generated `protocol/extensionpb`) are public;
- `pkg/watch` is a general-purpose library with no Sauron concept in it;
- `internal/relay` and `internal/wire` are the SDK's own.

What each holds:

- **`plugin-sdk/extension`** is what a plugin's `main` and its operations use (`doc.go`, `extension.go`, `schema.go`, `values.go`, `options.go`, `server.go`, `service.go`, `diagnostics.go`, `http.go`, `logging.go`).
  - A plugin's `main` calls `extension.Serve(ctx, …)` with its `extension.Factory` and one `WithService` per service. `NewGRPCPlugin` serves in process, for tests.
  - The `Factory` declares the sentences (`Capabilities() []Capability`, static), the schema of its settings (`Schema() Schema`, static, required: an empty `Schema` takes no settings; [Settings schema](#settings-schema)) and builds the `Extension` from the settings (`New`). The `Extension` holds the operations and `Close`, and no `Capabilities`.
  - Every operation has one signature, `extension.Operation`: a `Request` in, a `Response` out.
  - A `Capability`, returned by the `Factory`, declares a sentence (`Expression: expression.MustParse("…")`) and names its operation by its full gRPC path, so Sauron invokes that path and gRPC routes it. Its `Description` and `Example` are what `sauron vocabulary` shows for the sentence ([Describing a sentence](#describing-a-sentence)).
  - `WithService` serves a Go type's operation methods by reflection. An operation is `func(ctx, Request) (Response, error)`, optionally with the sentence's values as parameters after the `Request`, converted by `step.Convert` (a text becomes a `Glob` or a `*regexp.Regexp` through the `TextUnmarshaler` rule). A parameter of a defined type takes a value of another type only from a string, and only when it or its pointer implements `encoding.TextUnmarshaler`; a basic type takes one of the same kind (`int64` to `int`). `Serve` refuses a sentence whose operation's parameters can't take its values (`expression.Accepts`), when the plugin starts, naming the sentence.
  - `Request.Input` carries the scenario's values as `*extension.Values` (a snapshot), the `GitRef` and the `Workflow`. An operation's `Set`/`Unset` on them, then its `Response.Changes`, travel back in order as changes; there is no other way to change Sauron's values.
  - `Request.Input.Files` (`*extension.Files`, a `step.Files`) carries the scenario's files by path, never their content, and its folder (`Dir`). An operation reads a file at its path, and writes one in `Dir` before naming it with `SetFile` (a path absolute or relative to `Dir`, and inside it); its `SetFile`/`UnsetFile`, then its `Response.FileChanges`, travel back in order, after the values' changes. Sauron removes the folder, and every file in it, once the scenario ends.
  - `SettingError` names a setting the Factory rejects; `HTTPClient` is an HTTP client that propagates the trace.
  - `extension.Logger(ctx)` (`logging.go`) is the `*slog.Logger` an operation logs with: it writes hclog's JSON lines to stderr, which go-plugin parses and Sauron logs with its own, carrying the `trace.id` and `span.id` of ctx's span (an operation's ctx holds the call's, which continues Sauron's trace whether or not the plugin's spans are relayed), so a line lands in its scenario's `logs.jsonl`. The ids are read once, from the ctx given to `Logger`. Every level from Debug up is written; Sauron drops what is below its `log.level`. An attribute or a group keyed `@level`, `@message` or `@timestamp` is dropped, as go-plugin owns those keys; one keyed `msg`, `level` or `time` keeps its key.
  - It re-exports the step types a plugin needs (`Glob`, `Table`, `DocString`, `Date`, `Size`).
- **`plugin-sdk/step`** is what a step works with: the value types (`Table` with `Read`, `Column`/`Row` and `ErrTable`, `DocString`, `Glob` with `ParseGlob`/`Match` and `ErrUnsupportedGlob`, `Date`, `Size` with `ParseSize`), `Assignable`/`Convert`/`Value`, and the run so far (`GitRef`, `Workflow`, `MergeRequest`, `Event*`, the `Values` interface with `Assign`/`Normalize`, `ErrNoValue`, `ErrKey` with `CheckKey`, and the `Files` interface with `ResolveFile`, `ErrNoFile`, `ErrOutsideDir`).
- **`plugin-sdk/step/expression`** is how a sentence is written: `Parse`/`MustParse` (errors wrap `ErrExpression`), `Expression{Text, Words, Parameters, Block}` (`NoBlock`, `TableBlock`, `DocStringBlock`), the parameter types and the Go type each delivers (`Names`, `GoType`), which of them may be quoted (`Quotable`, `Parameter.Quoted`, [Quoting](#quoting)), and `Accepts`. An unknown lowercase identifier parses as a custom placeholder (`Parameter{Name: <name>, Type: expression.Custom}`, with a nil `GoType`), and `CheckCustomName` is the rule for its name, which Sauron's configuration uses too ([Custom placeholders](#custom-placeholders)). Sauron and the plugins read sentences with the same lexer; cli builds its regular expressions from the `Words`, and a cli test checks every `expression.Names()` entry against its capture.
- **`plugin-sdk/internal/wire`** is the model of an operation call (`Request`, `Response`, `Values`, `Files`, changes) and of a settings schema (`Schema`, `Attribute`, `AttributeType`, with `CheckSchema`), and the full codec, which `extension` and `protocol` both serve; each mapping is round-trip tested there. **`plugin-sdk/internal/relay`** is the plugin side of the trace relay.
- **`plugin-sdk/pkg/watch`** waits: `Until(ctx, probe, opts...)` polls while the probe returns an `ErrNotYet` error (`NotYet(pending)`), until it returns a value or fails, or the ctx deadline passes (`ErrExpired`); a ctx with no deadline is refused. The first probe is immediate; the interval is a fixed 5s, unless `WithInterval(initial, max)` is given: it waits `initial`, then doubles the wait up to `max`. `Await`/`Check`/`NotYet` build on it.

## A minimal plugin

One sentence, `the greeting "{string}" should be polite`, checked by one operation, with one required setting:

```go
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/delfimarime/sauron/plugin-sdk/extension"
	"github.com/delfimarime/sauron/plugin-sdk/step/expression"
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
- `Serve` checks every capability against the services when the plugin starts: one whose operation's parameters cannot take its sentence's values (`expression.Accepts`) makes it return at once, naming the sentence. A `Schema` that breaks its rules ([Settings schema](#settings-schema)) does the same.
- A check that does not hold returns its failure in `Response.Error`, which fails the step.
- Built with `go build`, the binary is declared in Sauron's configuration:

  ```yaml
  apiVersion: sauron.delfimarime.github.io/v1alpha1
  kind: Configuration
  spec:
    plugins:
      greeter:
        file: greeter
        settings:
          salutation: Good morning
  ```

### Settings schema

A plugin declares every setting it takes, and Sauron checks the plugin's settings against it before it sends them (the configuration's `plugins.<name>.settings` and the environment variables that set them: the CLI's [configuration](../cli/README.md#configuration)).

```go
func (factory) Schema() extension.Schema {
	return extension.Schema{
		"url":     {Type: extension.TypeString, Required: true, Description: "The registry."},
		"retries": {Type: extension.TypeNumber},
		"hosts":   {Type: extension.TypeStringList},
		"auth": {Type: extension.TypeObject, Attributes: extension.Schema{
			"user":  {Type: extension.TypeString, Required: true},
			"token": {Type: extension.TypeString, Required: true, Sensitive: true},
		}},
	}
}
```

- **A `Schema`** maps each attribute's name to its `Attribute` (`Type`, `Required`, `Sensitive`, `Description`, and `Attributes` for an object), at every level. A name is `[a-z][a-z0-9_]*`, because viper folds the keys of `settings` to lower case and splits them on dots. A setting's dotted path (`auth.token`) is the `Key` of a `SettingError` that names a setting. Sauron's diagnostics use it too, except for a list item, keyed by its index (`hosts[1]`), and a variable's value that does not parse or sets a list, keyed by the variable (`SAURON_PLUGIN_VAULT_RETRIES`).
- **The types and what `New` receives** in `Configuration.Settings`: `TypeString` a `string`, `TypeNumber` a `float64`, `TypeBool` a `bool`, `TypeStringList` a `[]any` of strings, `TypeObject` a `map[string]any`. An absent optional attribute is absent from the map; there are no defaults.
- **`Required`** means present, not non-empty: an empty string or list is present, so a check for an empty value is `New`'s. It is checked when the object holding the attribute is present: the settings themselves always are, and so is a required object, whose members are checked whether any is set or not and which `New` receives empty when none is. So an optional object may have required members, and a required object whose members are all sensitive passes `sauron validate` without credentials.
- **`Sensitive`** marks a secret, which Sauron takes only from the environment and masks in its outputs. Only a string, a number or a bool may be sensitive.
- **`Serve` refuses**, when the plugin starts, a schema with an attribute that has no type or one it does not know, a name that breaks the rule, a sensitive list or object, an object with no attributes, or attributes on anything but an object, and two settings that read one environment variable, which Sauron would refuse at every start. Each fault is one line: every fault of each attribute, in the order of the paths, such as `schema: attribute "hosts": a list of strings cannot be sensitive`, then each shared variable, such as `schema: attributes "auth.token" and "auth_token" read one variable, SAURON_PLUGIN_<NAME>_AUTH_TOKEN`. Sauron refuses the same schema from a plugin written in another language (`protocol.DecodeSchema`).
- **`New` may still refuse** settings the schema allows, with a `SettingError`: a URL that does not parse, two settings that exclude each other.
- **On the wire** the schema is `CapabilitiesResponse.schema`, a map of the proto `Attribute`, read once after the handshake with the sentences.

### Describing a sentence

- `Description` says what the sentence checks, in a sentence or two.
- `Example` is a step that matches the sentence, as written in a scenario without its keyword; a block sentence's example ends with the colon, and its block follows on the next lines, indented by two spaces.
- Both are optional on the wire (fields 3 and 4 of the proto `Expression`), but without them the sentence shows empty in `sauron vocabulary`.
- A plugin's sentences are always listed with the keyword `Then`: a plugin checks, it does not act.

### Quoting

The sentence decides whether a value is written between quotes, not its type:

```go
expression.MustParse(`the image "{string}" should be at most {size}`) // the image "alpine" should be at most 512MiB
expression.MustParse(`the tag {string} is pushed`)                    // the tag v1.2.0 is pushed
```

- **Quotes directly around a placeholder** belong to it: `Parse` strips them from the `Words` and sets `Parameter.Quoted`. A quote on one side only, or away from a placeholder, stays in the words, and a backslash escapes nothing in a declaration. A quote that closes one placeholder cannot open the next.
- **Only the text types may be quoted:** `{string}`, `{url}`, `{glob}`, `{regexp}` and `{[]string}` (`Quotable`). `"{int}"`, `"{duration}"`, `"{bool}"`, `"{status}"`, `"{enum:…}"`, `"{size}"`, `"{[]int}"` and the like fail `Parse` with `cannot be quoted`.
- **A custom placeholder** may be written either way; Sauron, which knows its type, refuses a quoted one whose type is not text.
- **The pattern on the wire** is the declaration as written, quotes included, and Sauron parses it with the same `Parse`, so no field carries `Quoted`.

### Custom placeholders

A sentence may name a placeholder type the plugin does not define, such as `{environment}`: Sauron's configuration defines it (`spec.types`, see the CLI's [configuration](../cli/README.md#configuration)), which the plugin process cannot see.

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

## Protocol

- **`plugin-sdk/protocol`** is what Sauron and a plugin agree on: `Handshake` (protocol version 5), `Kind`, `Propagator`, the generated `extensionpb`, and the host's half of the codec (`EncodeRequest`, `DecodeResponse`, `DecodeSchema`).
  - Version 3 moved the sentences before `Configure`; version 4 renamed the proto package to `sauron.extension.v1`, which changes every gRPC method path; version 5 adds the settings schema to the `Capabilities` response (`Factory.Schema`). A host of another version is refused at the handshake (`incompatible API version … Plugin version: 5, Client versions: [2]`).
  - Arguments travel as the typed `Argument` message (a `oneof` per parameter type, `google.protobuf.Duration`/`Timestamp`, `Table` as header plus rows, `DocString` with its media type, any `encoding.TextMarshaler` as text); `Request.Arguments` holds them decoded, a list as `[]any`.
- **The order of the calls**, as Terraform reads a provider's schema before it configures it:
  1. after the handshake, Sauron calls `Capabilities`, which `Serve` answers from the `Factory` (the sentences and the schema), with no settings; every command that needs the sentences (`run`, `validate`, `vocabulary`) does this;
  2. Sauron checks the plugin's settings against the schema, with no call to the plugin (the CLI's [Plugins](../cli/README.md#plugins-internalintegrationplugin) says which commands do);
  3. only to run scenarios, Sauron calls `Configure` once with the checked settings and the trace broker ID, which calls the `Factory`'s `New`; settings it rejects come back as diagnostics;
  4. the operations answer `FailedPrecondition` until `Configure` has succeeded.
- **`plugin-sdk/api/`** holds the protobuf contracts: one buf module (`buf.yaml`, STANDARD lint), laid out by package (`api/sauron/extension/v1`). The code is generated where each `go_package` says (`protocol/extensionpb`).
- **Generating the code:** after changing a contract under `api/`, run `make plugin-sdk/proto` ([Commands](#commands)).
- **Plugin traces are relayed through Sauron** (Sauron's half is in the CLI's [Plugins](../cli/README.md#plugins-internalintegrationplugin)):
  - On the plugin side, `Configure` dials the broker ID Sauron sent (`ConfigureRequest.trace_broker_id`) and installs the relay (`internal/relay`). Its exporter sends each span as it ends, with no retries, because go-plugin closes the broker before the plugin exits.
  - Neither side traces go-plugin's own services.

## Versioning and releases

- The SDK's version is the `version` in `plugin-sdk/package.json`.
- A release is the Git tag `plugin-sdk/vX.Y.Z` of that version: Go finds a module in a subdirectory by tags prefixed with its path, so a plugin requires `github.com/delfimarime/sauron/plugin-sdk vX.Y.Z`.
- A change of the protocol version (`protocol.Handshake`, version 5 today) is a new major version of the SDK; while the SDK is at 0.x, a new minor version. A plugin built with one SDK version speaks one protocol version.
- No release workflow exists yet: tags are made by hand.

## Commands

Run them from the repo root (the root `Makefile` delegates to `plugin-sdk/Makefile`):

```sh
make plugin-sdk/test        # go test -race ./...
make plugin-sdk/cover       # coverage profile + total (mock packages are left out)
make plugin-sdk/lint        # golangci-lint 2.14.0
make plugin-sdk/proto       # buf lint + generate the plugin gRPC code from plugin-sdk/api/ (buf 1.50.0, via go run)
```

## CI

`ci.yaml` calls `.github/workflows/plugin-sdk.yaml` (see the root [CI](../README.md#ci) for when): lint with a tidy check, test with coverage, and proto drift (`make proto`, then no diff).
