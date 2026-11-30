# Sauron plugin SDK

`github.com/raitonbl/sauron/plugin-sdk` is what a plugin author imports to write an extension, and what Sauron and a plugin agree on. What Sauron is and the other modules are in the root [README](../README.md), and the glossary is on the documentation site, under [Concepts](https://raitonbl.github.io/sauron/introduction/concepts/#glossary); the rules this module follows are in [CONSTITUTION.md](CONSTITUTION.md), on top of the root [CONSTITUTION](../CONSTITUTION.md).

An external extension is configured the way Terraform configures a provider. The plugin's side is this module; Sauron's side is `cli/internal/integration/plugin` ([cli/README.md](../cli/README.md#plugins-internalintegrationplugin)), and how a user declares a plugin is in its [configuration](https://raitonbl.github.io/sauron/use/configuration/#configuration) (`plugins`).

How to build a plugin, from a minimal one to describing, quoting and custom placeholders, is on the documentation site, under [Building a plugin](https://raitonbl.github.io/sauron/use/extend/building-a-plugin/); the settings schema, the protocol and versioning and releases are under [The plugin contract](https://raitonbl.github.io/sauron/use/extend/plugin-contract/).

## Packages

Laid out by context, with no binary: no `cmd/` and no root package.

- `api/sauron/extension/v1/` (with `buf.yaml`, `buf.gen.yaml` at the module root) is the wire spec;
- `extension`, `step`, `step/expression` and `protocol` (with the generated `protocol/extensionpb`) are public;
- `pkg/watch` is a general-purpose library with no Sauron concept in it;
- `internal/relay` and `internal/wire` are the SDK's own.

What each holds:

- **`plugin-sdk/extension`** is what a plugin's `main` and its operations use.
- **`plugin-sdk/step`** is what a step works with: the value types and the run so far.
- **`plugin-sdk/step/expression`** is how a sentence is written.
- **`plugin-sdk/protocol`** is what Sauron and a plugin agree on: the handshake, the generated `extensionpb` and the host's half of the codec.
- **`plugin-sdk/pkg/watch`** waits: it polls a probe until it returns a value or fails, or the context's deadline passes.
- **`plugin-sdk/internal/wire`** is the model of an operation call (`Request`, `Response`, `Values`, `Files`, changes) and of a settings schema (`Schema`, `Attribute`, `AttributeType`, with `CheckSchema`), and the full codec, which `extension` and `protocol` both serve; each mapping is round-trip tested there. **`plugin-sdk/internal/relay`** is the plugin side of the trace relay.

What `extension`, `step`, `step/expression` and `pkg/watch` offer a plugin author is on the documentation site, under [Building a plugin](https://raitonbl.github.io/sauron/use/extend/building-a-plugin/#packages).

## Protocol

- **`plugin-sdk/api/`** holds the protobuf contracts: one buf module (`buf.yaml`, STANDARD lint), laid out by package (`api/sauron/extension/v1`). The code is generated where each `go_package` says (`protocol/extensionpb`).
- **Generating the code:** after changing a contract under `api/`, run `make plugin-sdk/proto` ([Commands](#commands)).

The handshake and its versions, the arguments, the order of the calls and the trace relay are on the documentation site, under [The plugin contract](https://raitonbl.github.io/sauron/use/extend/plugin-contract/#protocol).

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
