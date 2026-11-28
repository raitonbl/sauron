# Plugin SDK constitution

The rules of the `plugin-sdk` module. They add to the root [CONSTITUTION](../CONSTITUTION.md) and, within `plugin-sdk`, win on conflict. What the code does and how it is laid out is in [README.md](README.md).

## Layout

- **The SDK is laid out by context.** Packages used together live together; what each package is for is in the README's [Packages](README.md#packages). `pkg/` holds only libraries with no Sauron concept in them. The SDK ships no binary, so it has no `cmd/`, no root package and no mocks.

## Dependencies

depguard enforces these:

- **Nothing imports `cli`**, and **nothing imports godog**.
- **`pkg/**`** imports no SDK package.
- **`step/**`** never imports `extension`, `protocol` or `step/expression`; **`step/expression/**`** never imports `extension` or `protocol`. `extension` and `protocol` sit above `step/expression`, which sits above `step`.
- **`internal/wire/**`** never imports `extension` or `protocol` (only `protocol/extensionpb`).
- **testify** only in `_test.go` files and `**/mock/**`.

## Tests

- **The mocks:** `extension.MockBased{Extension,Factory}`, in `_test.go` files.

## Tooling

- **Generated code is committed:** the protobuf code from `make plugin-sdk/proto`, which CI regenerates and diffs.
- **From the first release on, a change to a contract under `api/` that breaks a plugin raises `protocol.Handshake.ProtocolVersion`**, and the versions list on [The plugin contract](https://delfimarime.github.io/sauron/use/extend/plugin-contract/#protocol) gets a line. Until that release the protocol stays at 1 and the SDK at `1.0.0`.
