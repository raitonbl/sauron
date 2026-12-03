# Plugin SDK constitution

The rules of the `plugin-sdk` module, by the pillars of the root [CONSTITUTION](../CONSTITUTION.md). What the code does and how it is laid out is in [README.md](README.md).

## V. Architecture and dependency management

### Mandatory

- **The SDK is laid out by context:** packages used together live together (review).
- **`pkg/` holds only libraries with no Sauron concept in them** (depguard `pkg`, partly; review).
- **Nothing imports `cli`** (depguard `cli`), and **nothing imports godog** (depguard `godog`).
- **`pkg/**`** imports no SDK package (depguard `pkg`).
- **`step/**`** never imports `extension`, `protocol` or `step/expression`; **`step/expression/**`** never imports `extension` or `protocol`. `extension` and `protocol` sit above `step/expression`, which sits above `step` (depguard `step`, `expression`).
- **`internal/wire/**`** never imports `extension` or `protocol` (only `protocol/extensionpb`) (depguard `wire`).

### Verification

`make plugin-sdk/lint` runs depguard, in `plugin-sdk.yaml`'s `lint` job. The layout is checked in review.

## IX. Build, CI/CD and supply-chain security

### Mandatory

- **Generated code is committed:** the protobuf code from `make plugin-sdk/proto`, which CI regenerates and diffs (`plugin-sdk.yaml`'s `proto` job).

### Verification

`plugin-sdk.yaml`'s `proto` job runs `make proto`, then `git diff --exit-code`.
