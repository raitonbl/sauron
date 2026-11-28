# Constitution

The rules every module of Sauron follows. A change that breaks one is wrong, unless it changes this file too. What the code does and how it is laid out is in [README.md](README.md).

## Precedence

Each module has its own constitution. Its rules add to these and, within its module, win on conflict:

| Module | Constitution |
|---|---|
| `cli/` | [cli/CONSTITUTION.md](cli/CONSTITUTION.md): layering and depguard, configuration, fx wiring, command and use-case shape, language and binding, providers, the CLI's tests and mocks |
| `plugin-sdk/` | [plugin-sdk/CONSTITUTION.md](plugin-sdk/CONSTITUTION.md): the SDK's layout, its depguard rules, generated code, its mocks |
| `integration-test/` | [integration-test/CONSTITUTION.md](integration-test/CONSTITUTION.md): black box only, test data layout |
| `webapp/` | [webapp/CONSTITUTION.md](webapp/CONSTITUTION.md): the bundle loads nothing from outside, the API's decoders and live state, components, masking, the web app's tests |
| `docs/` | [docs/CONSTITUTION.md](docs/CONSTITUTION.md): writing, IDs, one-side links, citing sources, which source wins |

## One file per fact or rule

A fact or a rule lives in exactly one file. An engineering fact (build, layout, architecture, development commands) lives in a README. A user-facing fact (the glossary, configuration, the language, commands and flags, the report, telemetry, the plugin contract) lives on its one page of the documentation site under `docs/content/`, which [docs/README.md](docs/README.md) names. A rule lives in a CONSTITUTION, the root's when it concerns more than one module, else its module's. When a change alters one, update the file that holds it, and never copy it into another; link to it instead.

## Where code lives

- **The first rule that matches wins:**
  1. A plugin author calls it or receives it → `plugin-sdk`, public.
  2. Host and plugin must both agree on it (the wire, the handshake, trace propagation, which Go type each parameter type delivers, how a table is read, what a legal shared value is) → `plugin-sdk`. It is public where cli must call it; otherwise it goes in `plugin-sdk/internal/...` (`wire`, `relay`).
  3. Everything else → `cli/internal`. That includes turning step text into values (capture regexps, literals, converters, `Resolver`, `Format`, decoders), git ref rules and all provider machinery.

  When workflow-provider plugins come, their contracts move into `plugin-sdk` by the same rule.
- **The client stays with the host.** The SDK ships the shared wire and the plugin's server; Sauron's client and factory live in `cli`.
- **No `cli/pkg`.** Nothing outside Sauron imports the CLI; a public library goes in `plugin-sdk/pkg` if it has no Sauron concept, or is not public at all.
- **Dependency direction:** `cli` → `plugin-sdk`, never the reverse. `cli/go.mod` commits `replace github.com/raitonbl/sauron/plugin-sdk => ../plugin-sdk`, because `go.work` is git-ignored. The web app is the one component that is not Go: it builds into `cli/internal/server/webapp/static`, which `cli` embeds; `cli` never imports `web`'s source and `web` imports nothing from the Go modules.
- **No test dependency in any binary.** testify appears only in `_test.go` files and in `mock` packages (`**/mock/**`), so neither `sauron` nor a plugin binary links it. godog is never linked into a plugin binary. depguard enforces it in `cli` and `plugin-sdk`.

## Tests

- **In-package.** Tests live in the package they test, with no `<pkg>_test` packages, so unexported code can be tested directly.
- **File-based.** `<file>_test.go` holds the tests of what `<file>.go` defines, and nothing else (`run.go` ⇒ `run_test.go`). Two exceptions: `util_test.go`, the fixtures that more than one test file of the package uses, with one `errBoom`; and `cli/internal/usecase/plugin_test.go`, the test plugin its package's tests share, with that package's one `TestMain`. Small std-only helpers are copied per package under one name and signature; there is no shared test-helper package.
- **Table-driven.** One `Test<Unit>` per behaviour, with `// Arrange`, `// Act`, `// Assert` in each case and per-case mock expectations (`setup func(...)`). Rows differ in data and `setup` only, never in a behaviour flag that an `if` reads in Arrange or Act; one `if tt.wantErr != nil` in Assert is allowed. Split a table only when the arrangement or the assertions differ. A one-row table is a plain Arrange-Act-Assert test.
- **Mocks** are testify mocks named `MockBased<Interface>`. Where one lives:
  - **used by other packages' tests:** in `<pkg>/mock` (package `mock`), imported as `<pkg>mock`;
  - **used only by its own package's tests:** in that package, as `mock_based_<interface>_test.go`;
  - **an interface of `plugin-sdk`:** `cli` mocks it in its own `_test.go` files; the SDK ships no mocks.

  Each module's constitution lists its mocks.

## Code style

- **A function returns at most two results:** `(T, error)`, `(error)`, or the comma-ok `(T, bool)` for a lookup or parse that cannot fail. Values that belong together become a type; an optional result is the zero value (or an invalid `reflect.Value`), not a flag. A signature fixed by a library or an interface is exempt (client-go's `ScanAndCollect` callbacks, `io.RuneReader.ReadRune`).
- **No compile-time interface assertions** (`var _ I = (*t)(nil)`).
- **Comments are the exception.** Names, types and tests document the code. A comment, doc comment or package comment is written only for what they cannot say: (1) why complex logic is the way it is (an invariant, a limit, a security reason, a non-obvious algorithm); (2) a side effect (writes a file, starts a process, calls the network, changes shared state, blocks, cleans up); (3) a contract a reader would get wrong (ordering, units, concurrency, a surprising result). Never restate the name or signature, list parameters, narrate steps, name the interface or sentence implemented, or repeat the README. If a comment explains a name, rename it. The `// Arrange`, `// Act`, `// Assert` markers are structure and stay. Exported names under `internal/` need no doc comment; `plugin-sdk` keeps its doc comments. A package comment is one line; the rest is in the module's README.
- **No exports without an outside user,** except the parameter types of exported functions.

## Tooling and CI

- **Pinned tools:** golangci-lint, trivy and buf (via `go run`) are pinned to the versions in each module's README Commands ([cli](cli/README.md#commands), [plugin-sdk](plugin-sdk/README.md#commands)), buf's generators in `plugin-sdk/buf.gen.yaml`; Bun is pinned in `webapp/Makefile` (see [webapp](webapp/README.md#commands)). The targets that use golangci-lint, trivy or Bun refuse another version.
- **Linters, in both modules:** the standard set plus depguard, errorlint, forbidigo, gocognit (15) and wrapcheck (errors of Sauron's own modules and gRPC status errors are not wrapped).
- **One Make target per CI job, in every component, `webapp` included,** so a failure reproduces with `make <component>/<target>`.
- **`go.mod` and `go.sum` are tidy** in every module, `integration-test` included, although CI checks it only where a module's README says so.
- **GitHub Actions are pinned by SHA.**
- **Shared VS Code settings are versioned on purpose:** `.vscode/{settings,tasks,launch,extensions}.json` and `.vscode/*.code-snippets` are un-ignored. Everything else under `.vscode/`, and all of `.idea/`, is ignored.
