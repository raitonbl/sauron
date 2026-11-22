# Constitution

The rules every module of Hecate follows. A change that breaks one is wrong, unless it changes this file too. What the code does and how it is laid out is in [README.md](README.md).

## Precedence

Each module has its own constitution. Its rules add to these and, within its module, win on conflict:

| Module | Constitution |
|---|---|
| `cli/` | [cli/CONSTITUTION.md](cli/CONSTITUTION.md): layering and depguard, fx wiring, command and use-case shape, language and binding, providers, the CLI's tests and mocks |
| `plugin-sdk/` | [plugin-sdk/CONSTITUTION.md](plugin-sdk/CONSTITUTION.md): the SDK's layout, its depguard rules, generated code, its mocks |
| `integration-test/` | [integration-test/CONSTITUTION.md](integration-test/CONSTITUTION.md): black box only, test data layout |

## One file per fact or rule

A fact or a rule lives in exactly one file: a fact in a README, a rule in a CONSTITUTION, the root's when it concerns more than one module, else its module's. When a change alters one, update the file that holds it, and never copy it into another; link to it instead.

## Where code lives

- **P1, the first rule that matches wins:**
  1. A plugin author calls it or receives it → `plugin-sdk`, public.
  2. Host and plugin must both agree on it (the wire, the handshake, trace propagation, which Go type each parameter type delivers, how a table is read, what a legal shared value is) → `plugin-sdk`. It is public where cli must call it; otherwise it goes in `plugin-sdk/internal/...` (`wire`, `relay`).
  3. Everything else → `cli/internal`. That includes turning step text into values (capture regexps, fill modes, converters, `Resolver`, `Format`, decoders), git ref rules and all provider machinery.

  When workflow-provider plugins come, their contracts move into `plugin-sdk` by the same rule.
- **P1c, the client stays with the host.** The SDK ships the shared wire and the plugin's server; Hecate's client and factory live in `cli`.
- **No `cli/pkg`.** Nothing outside Hecate imports the CLI; a public library goes in `plugin-sdk/pkg` if it has no Hecate concept, or is not public at all.
- **Dependency direction:** `cli` → `plugin-sdk`, never the reverse. `cli/go.mod` commits `replace github.com/delfimarime/hecate/plugin-sdk => ../plugin-sdk`, because `go.work` is git-ignored.
- **No test dependency in any binary.** testify appears only in `_test.go` files and in `mock` packages (`**/mock/**`), so neither `hecate` nor a plugin binary links it. godog is never linked into a plugin binary. depguard enforces it in each module, and CI checks the dependencies of every non-mock `plugin-sdk` package.

## Tests

- **In-package.** Tests live in the package they test, with no `<pkg>_test` packages, so unexported code can be tested directly.
- **File-based.** `<file>_test.go` holds the tests of what `<file>.go` defines, and nothing else (`run.go` ⇒ `run_test.go`).
- **Table-driven.** One `Test<Unit>` per behaviour, with `// Arrange`, `// Act`, `// Assert` in each case and per-case mock expectations (`setup func(...)`).
- **Mocks** are testify mocks named `MockBased<Interface>`. Where one lives:
  - **used by other packages' tests:** in `<pkg>/mock` (package `mock`), imported as `<pkg>mock`;
  - **used only by its own package's tests:** in that package, as `mock_based_<interface>_test.go`;
  - **an interface of `plugin-sdk`:** `cli` mocks it in its own `_test.go` files; the SDK ships no mocks.

  Each module's constitution lists its mocks.

## Code style

- **No compile-time interface assertions** (`var _ I = (*t)(nil)`).
- **Minimal comments.** Write one only where the code is not self-explanatory, especially for side effects, ordering and shared state. Do not restate what a name already says.
- **No exports without an outside user,** except the parameter types of exported functions.

## Tooling and CI

- **Pinned tools:** golangci-lint, trivy, buf and its generators (via `go run`) are pinned to the versions in each module's README Commands ([cli](cli/README.md#commands), [plugin-sdk](plugin-sdk/README.md#commands)); the lint target refuses another golangci-lint.
- **Linters, in both modules:** the standard set plus depguard, errorlint, forbidigo, gocognit (15) and wrapcheck (errors of Hecate's own modules and gRPC status errors are not wrapped).
- **One Make target per CI job,** so a failure reproduces with `make <component>/<target>`.
- **`go.mod` and `go.sum` are tidy** in every module, `integration-test` included, although CI checks it only where a module's README says so.
- **GitHub Actions are pinned by SHA.**
- **Shared VS Code settings are versioned on purpose:** `.vscode/{settings,tasks,launch,extensions}.json` are un-ignored. Everything else under `.vscode/`, and all of `.idea/`, is ignored.
