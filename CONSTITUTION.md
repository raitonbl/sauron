# Constitution

The rules every module of Sauron follows, in ten pillars. A Mandatory rule binds: a change that breaks one is wrong, unless it changes this file too. A Recommended rule is the default: a change departs from it only with its reason stated in the change. Each rule ends with what enforces it: a depguard or forbidigo rule, a test, a Make target, a Makefile variable, or review. Why a rule was decided is in [DECISIONS.md](DECISIONS.md).

## Precedence

Each module has its own constitution. Its rules add to these and, within its module, win on conflict. The modules and their constitutions are listed once, in the [README](README.md#modules). A module's constitution lists only the pillars it adds to, under the same headings. A module rule that overrides a root rule is listed under that pillar's Exceptions in the module's file and names the root rule; without that entry the root rule holds. A rule that names a Go construct binds the Go modules only.

## I. Security

### Mandatory

- **A workflow's top level grants `contents: read`;** a job widens only what it needs (review).
- **The web server binds loopback only,** checks Host and Origin, refuses a body that changes state unless it is JSON, and answers every response with the content security policy `default-src 'self'` (`TestSecurity`; `scanBundle`).

### Recommended

None.

### Exceptions

None.

### Verification

`make cli/test` runs `TestSecurity`; in CI, `cli.yaml`'s `test` job runs it through `make cover`. `make webapp/build` runs `scanBundle`, in `webapp.yaml`'s `build` job. The workflows' permissions are checked in review.

## II. Performance

### Mandatory

- **A change justified by performance carries its measurement:** the benchmark or profile before and after, compared with benchstat; benchmarks run without `-race`, with `-count 10` (review; the `*_bench_test.go` benchmarks).

### Recommended

- **A benchmark measures at the sizes the system is built for:** about 500 scenarios per run, 2 to 5 concurrent executions, a handful of plugins (review).

### Exceptions

None.

### Verification

No CI job or Make target runs the benchmarks: a reviewer reads the before-and-after figures the change carries.

## III. Resource utilization

### Mandatory

- **Whoever creates a resource releases it,** in the stop hook of the graph that built it (review; `go test -race`).

### Recommended

None.

### Exceptions

None.

### Verification

`make cli/test` and `make plugin-sdk/test` run every test with the race detector; in CI, the `test` jobs of `cli.yaml` and `plugin-sdk.yaml` run them through `make cover`. Who releases what is checked in review.

## IV. Readability and maintainability

### Mandatory

- **A function returns at most two results:** `(T, error)`, `(error)`, or the comma-ok `(T, bool)` for a lookup or parse that cannot fail. Values that belong together become a type; an optional result is the zero value (or an invalid `reflect.Value`), not a flag (review).
- **Comments are the exception.** Names, types and tests document the code. A comment, doc comment or package comment is written only for what they cannot say: (1) why complex logic is the way it is (an invariant, a limit, a security reason, a non-obvious algorithm); (2) a side effect (writes a file, starts a process, calls the network, changes shared state, blocks, cleans up); (3) a contract a reader would get wrong (ordering, units, concurrency, a surprising result). Never restate the name or signature, list parameters, narrate steps, name the interface or sentence implemented, or repeat the README. If a comment explains a name, rename it. Exported names under `internal/` need no doc comment. A package comment is one line; the rest is in the module's README (review; `make cli/lint` rejects a comment naming the interface it implements).
- **Nothing is called a "port":** no type, file, record or page (review; a whole-word grep).
- **A flat package rather than a needless sub-package** (review).

### Recommended

None.

### Exceptions

- A signature fixed by a library or an interface is exempt from **A function returns at most two results** (client-go's `ScanAndCollect` callbacks, `io.RuneReader.ReadRune`).
- `plugin-sdk` keeps its doc comments, against **Comments are the exception**.

### Verification

`make cli/lint` runs the comment check, in `cli.yaml`'s `lint` job. The rest is checked in review.

## V. Architecture and dependency management

### Mandatory

- **Where code lives: the first rule that matches wins:**
  1. A plugin author calls it or receives it → `plugin-sdk`, public.
  2. Host and plugin must both agree on it (the wire, the handshake, trace propagation, which Go type each parameter type delivers, how a table is read, what a legal shared value is) → `plugin-sdk`. It is public where cli must call it; otherwise it goes in `plugin-sdk/internal/...` (`wire`, `relay`).
  3. Everything else → `cli/internal`. That includes turning step text into values (capture regexps, literals, converters, `Resolver`, `Format`, decoders), git ref rules and all provider machinery.

  When workflow-provider plugins come, their contracts move into `plugin-sdk` by the same rule (review).
- **`cli/pkg` holds only libraries that import nothing of Sauron;** nothing outside the module is promised them, and a library a plugin author needs goes in `plugin-sdk/pkg` (depguard `pkgevent`, `pkgfs`, `pkgbrowser`, `pkgprocgroup`).
- **Dependency direction:** `cli` → `plugin-sdk`, never the reverse (depguard `cli`, plugin-sdk).
- **The web app and the Go modules share no source:** `cli` never imports the web app's source, and the web app imports nothing from the Go modules (review).
- **No test dependency in any binary:** testify appears only in `_test.go` files and in mock packages (`**/mock/**`), so neither `sauron` nor a plugin binary links it (depguard `testonly`, both modules).
- **godog is never linked into a plugin binary** (depguard `godog`, plugin-sdk).

### Recommended

None.

### Exceptions

None.

### Verification

`make cli/lint` and `make plugin-sdk/lint` run depguard, in the `lint` jobs of `cli.yaml` and `plugin-sdk.yaml`. The placement rules are checked in review.

## VI. Simplicity and engineering discipline

### Mandatory

- **No compile-time interface assertions** (`var _ I = (*t)(nil)`) (review).
- **An exported name has a caller outside its package;** a name used only by other packages' tests, reached only through an exported signature or field, or a parameter type of an exported function stays exported (review).
- **No interface with one caller and no mock in use;** a map key with a natural string form is that string, not a struct (review).
- **No checker package in a module:** a rule is enforced by the configuration of a linter already run, or by review (review).

### Recommended

- **DRY, KISS, YAGNI and SOLID, applied pragmatically** (review).
- **The options pattern for optional configuration,** even with one option (review).

### Exceptions

None.

### Verification

Review.

## VII. Reliability and observability

### Mandatory

- **Every blocking call takes the caller's `ctx`;** code never makes its own with `context.Background` or `context.TODO` (forbidigo, both modules).

### Recommended

None.

### Exceptions

None.

### Verification

`make cli/lint` and `make plugin-sdk/lint` run forbidigo, in the `lint` jobs of `cli.yaml` and `plugin-sdk.yaml`.

## VIII. Testing and quality

### Mandatory

- **In-package.** Tests live in the package they test, with no `<pkg>_test` packages, so unexported code can be tested directly (review).
- **File-based.** `<file>_test.go` holds the tests of what `<file>.go` defines, and nothing else (`run.go` ⇒ `run_test.go`) (review).
- **No shared test-helper package.** Small std-only helpers are copied per package under one name and signature (review).
- **Table-driven.** One `Test<Unit>` per behaviour, with `// Arrange`, `// Act`, `// Assert` in each case and per-case mock expectations (`setup func(...)`); the markers are structure and stay. Rows differ in data and `setup` only, never in a behaviour flag that an `if` reads in Arrange or Act; one `if tt.wantErr != nil` in Assert is allowed, and so is a nil check on an optional `setup` or assertion function (`if tt.assert != nil`), which is data, not a flag. Split a table only when the arrangement or the assertions differ. A one-row table is a plain Arrange-Act-Assert test (review).
- **Mocks are testify mocks named `MockBased<Interface>`,** never hand-written fakes or stubs; there is no exception (review).
- **Where a mock lives:** one used by other packages' tests in `<pkg>/mock` (package `mock`), imported as `<pkg>mock`; one used only by its own package's tests in that package, as `mock_based_<interface>_test.go`; an interface of `plugin-sdk` is mocked by `cli` in its own `_test.go` files, and the SDK ships no mocks (review).
- **The tests of `cli` and `plugin-sdk` run with the race detector** (`make cli/test`, `make plugin-sdk/test`).

### Recommended

- **Test first:** the failing test before the code (review).

### Exceptions

- Against **File-based**: `util_test.go` holds the fixtures that more than one test file of its package uses, with one `errBoom`.

### Verification

`make cli/test`, `make plugin-sdk/test` and `make integration-test/test` run the tests; in CI, the `test` jobs of `cli.yaml` and `plugin-sdk.yaml` (`make cover`) and of `integration-test.yaml`. The tests' shape is checked in review.

## IX. Build, CI/CD and supply-chain security

### Mandatory

- **Pinned tools:** golangci-lint, trivy, buf, Bun and Zola are pinned by the Makefile variables `GOLANGCI_LINT_VERSION`, `TRIVY_VERSION`, `BUF_VERSION`, `BUN_VERSION`, `ZOLA_VERSION`, and buf's generators in `plugin-sdk/buf.gen.yaml`. buf runs at its version through `go run`; the targets that run the others refuse another version (the Makefiles' `require`).
- **Linters, in both Go modules:** the standard set plus depguard, errorlint, forbidigo, gocognit (15) and wrapcheck (errors of Sauron's own modules and gRPC status errors are not wrapped) (`cli/.golangci.yml`, `plugin-sdk/.golangci.yml`).
- **One Make target per CI job, in every component, `webapp` included,** so a failure reproduces with `make <component>/<target>` (review).
- **`go.mod` and `go.sum` are tidy** in every module (the tidy steps of `cli.yaml` and `plugin-sdk.yaml`).
- **The binary and the web bundle each have a CycloneDX SBOM, and a HIGH or CRITICAL vulnerability fails the build.** An SBOM that lists no package fails; a vulnerability with no fix fails too. An exception is only an entry of `.trivyignore.yaml` with the advisory's id, a statement of why, and an expiry at most 90 days ahead, never a flag or a lower severity (`make cli/scan`, `make webapp/scan`).
- **The one required check is `ci.yaml`'s `gate`;** `ci.yaml` runs once per push, so a pull request shows its head commit's run; every other job of `ci.yaml` is one of its needs, and only `gate` runs under `if: always()` (review).
- **The binary embeds the bundle the web app's workflow built and scanned;** the Go job installs no Bun (review).
- **GitHub Actions are pinned by SHA** (review).
- **Container images are pinned by digest** (review).
- **A release is a tag `v<version>` on `main`, `<version>` being `cli/package.json`'s,** published as `<version>-RELEASE` with the four binaries, their SBOMs and `SHA256SUMS`, after every module's checks, builds, scans and integration tests passed; a branch push runs only `ci.yaml`, such a tag only `release.yaml` (`make cli/release-check`, `make cli/release-assets`).
- **Shared VS Code settings are versioned on purpose:** `.vscode/{settings,tasks,launch,extensions}.json` and `.vscode/*.code-snippets` are un-ignored. Everything else under `.vscode/`, and all of `.idea/`, is ignored (review).

### Recommended

None.

### Exceptions

- `integration-test`'s `go.mod` and `go.sum` are kept tidy but not checked in CI, against **`go.mod` and `go.sum` are tidy**.

### Verification

The Makefiles' `require` runs in every target that uses a pinned tool. `make cli/lint` and `make plugin-sdk/lint` run the linters, in the `lint` jobs of `cli.yaml` and `plugin-sdk.yaml`, which also check that `go.mod` and `go.sum` are tidy. `make cli/scan` runs in `cli.yaml`'s `scan` job, `make webapp/scan` in `webapp.yaml`'s. `make cli/release-check` runs in `release.yaml`'s `guard` job, `make cli/release-assets` in its `publish` job. The workflows, the images and `.gitignore` are checked in review.

## X. Documentation and decision traceability

The site's own rules (writing, IDs, links, sources, records) are this pillar for `docs/`: [docs/CONSTITUTION.md](docs/CONSTITUTION.md).

### Mandatory

- **A fact or a rule lives in exactly one file:** how to build and run a module in its README; how the system fits together in `ARCHITECTURE.md`, and how one module works inside in its README's Architecture section; why a decision was taken in the record `DECISIONS.md` indexes; a user-facing fact on its page of the site, which `docs/README.md` names; a rule in a CONSTITUTION, the root's when it concerns more than one module. When a change alters one, update that file and link it elsewhere; never copy it (review).
- **A decision that [docs/CONSTITUTION.md, "ADR or not"](docs/CONSTITUTION.md#adr-or-not) calls for has a record** indexed in [DECISIONS.md](DECISIONS.md) (review).
- **Before the first release, nothing is superseded:** until the first tag `v<version>` is published, an outdated record is rewritten in place, the plugin protocol's version stays 1 and the SDK's `1.0.0`, every document and API Sauron versions stays at `v1`, and requirement IDs are renumbered in place (review).
- **From the first release, what was published stays:** an outdated record is superseded by a new one, which names it, and keeps its text with the status `superseded`; a requirement or acceptance criterion ID is never renumbered or reused, so a removed one leaves a gap; a breaking change to the plugin protocol is protocol version 2 and a new major version of the SDK, and to a document or API Sauron versions a new version beside the old one; `cli/package.json`'s version follows Semantic Versioning 2.0.0 (review; `check.py` R5 accepts the status).
- **Commits follow Conventional Commits 1.0.0:** `<type>(<scope>): <subject>`, and a body that says why (no check).

### Recommended

None.

### Exceptions

None.

### Verification

`make docs/check` checks the site's pages, and the links to the site from the READMEs, the constitutions, `AGENTS.md`, `ARCHITECTURE.md` and `DECISIONS.md`, in `docs.yaml`'s `site` job. The rest is checked in review.
