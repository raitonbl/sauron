# Sauron

Sauron is a CLI that tests CI/CD workflows (GitHub, GitLab, Argo Workflows) with scenarios written in a closed Gherkin vocabulary. The product specification is the documentation site, https://delfimarime.github.io/sauron, built from [docs/](docs/README.md).

**Status:** `run` binds every scenario's steps to the providers: the GitLab and GitHub providers implement every repository and engine sentence, and the Argo Workflows provider every engine sentence but the Git-only ones. A step no sentence matches errors its scenario as not implemented.

The rules the code follows are in [CONSTITUTION.md](CONSTITUTION.md).

## Modules

A monorepo of three independent Go 1.27 modules. Each has its own README (what it holds and how it works) and CONSTITUTION (the rules that add to the root ones):

| Module | README | CONSTITUTION |
|---|---|---|
| `cli/` (`github.com/delfimarime/sauron/cli`) | [cli/README.md](cli/README.md): the `sauron` binary: its commands and flags, units of test, configuration, the language, the vocabulary and its document, telemetry, its architecture, `make cli/*` and `cli.yaml` | [cli/CONSTITUTION.md](cli/CONSTITUTION.md): layering and depguard, configuration, fx wiring, command and use-case shape, binding sentences, provider rules, the CLI's tests and mocks |
| `plugin-sdk/` (`github.com/delfimarime/sauron/plugin-sdk`) | [plugin-sdk/README.md](plugin-sdk/README.md): for plugin authors: the packages and why, a minimal plugin, the protocol and proto generation, versioning and releases, `make plugin-sdk/*` and `plugin-sdk.yaml` | [plugin-sdk/CONSTITUTION.md](plugin-sdk/CONSTITUTION.md): the SDK's layout, its depguard rules, generated code |
| `integration-test/` (`github.com/delfimarime/sauron/integration-test`) | [integration-test/README.md](integration-test/README.md): what it checks and how, `testdata/`, running it, `integration-test.yaml` | [integration-test/CONSTITUTION.md](integration-test/CONSTITUTION.md): black box only, test data layout |

How they relate:

```
                       replace => ../plugin-sdk
  cli  ────────────────────────────────────────────►  plugin-sdk
  (sauron binary)                                     (Go library)
     ▲  │                                                  ▲
     │  │ starts, then calls over gRPC                     │ imports
     │  │ (the protocol: handshake, codec, traces)         │
     │  └────────────────────────────────────────────►  a plugin binary
     │
     │ runs the built binary (black box)
  integration-test
```

- `cli` builds against the sibling `plugin-sdk` through the `replace` in `cli/go.mod`.
- A plugin is a separate binary built with `plugin-sdk`; Sauron starts it and talks to it over the protocol `plugin-sdk/protocol` defines.
- `integration-test` imports neither: it runs the `sauron` binary `make cli/build` produces.

## Repository layout

There is no `go.work`: it is git-ignored, so create one locally if your IDE needs it.

- `cli/`, `plugin-sdk/`, `integration-test/`: the modules above.
- `docs/`: the documentation site (Zola): [docs/README.md](docs/README.md) and [docs/CONSTITUTION.md](docs/CONSTITUTION.md).
- `Makefile`: delegates to the modules (see [Commands](#commands)).
- `.github/workflows/`: `ci.yaml`, one workflow per module and `docs.yaml` (see [CI](#ci)).

## Commands

Run them from the repo root; the root `Makefile` delegates `make <component>/<target>` to `<component>/Makefile` (`cli`, `plugin-sdk`, `integration-test`, `docs`), e.g. `make cli/build`, `make plugin-sdk/test`, `make integration-test/test`, `make docs/build`. Each module's README lists its targets, and [docs/README.md](docs/README.md#commands) the site's.

## Glossary

| Term | Meaning |
|---|---|
| Feature / Scenario | A Gherkin file (`*.feature`), and one test in it. A feature file is a unit of its own, with its own verdict; scenarios in no group run in parallel, a group's one after another (see [Units of test](cli/README.md#units-of-test)). |
| Book | A directory of tests: the feature files directly inside it. `run` and `validate` take one path, a feature file or a book. |
| Step | One sentence of a scenario, with its block (a table or a doc string). The SDK's `step` package holds what a step works with: the value types and the run so far. |
| Sentence | A step of the closed language, declared as an expression. |
| Expression | How a sentence is written: words and typed placeholders, such as `job "{string}" should take at most {duration}` (`step/expression`). Quotes around a text placeholder make its value quoted in a step; without them it is bare. |
| Parameter type | A placeholder's type (`string`, `glob`, `regexp`, `status`, `duration`…), which names the one Go type its value delivers; `{table}` and `{docstring}` are blocks, not parameters. |
| Custom type | A placeholder type the configuration defines (`spec.types.<name>`, a JSON Schema of one simple type), which a plugin's sentence names as `{<name>}`; Sauron resolves it (`runtime.Types`) and checks it, and the plugin receives the base value. |
| Vocabulary | The sentences a scenario may use with the configured repository, engine and plugins, every placeholder type and the dynamic values; `sauron vocabulary` shows it as a page, or as the versioned `Vocabulary` document in JSON or YAML. |
| Runtime | How a step runs: the binder, the dynamic values and the State (`integration/runtime`). Generic: what is service-specific is injected. |
| Binder | What turns a step's text into a typed call: it captures each value, fills its dynamic values, decodes or converts it, and calls what the sentence is bound to, a Sauron method or a plugin's operation (`runtime.Binder`, `runtime.Invoker`). |
| Repository | The Git host project a scenario changes: branches, staged files, commits, merge requests. |
| Engine | What runs workflows and is asserted on: jobs, logs, artifacts, status. |
| CI | An engine that is the repository's own (GitLab CI, GitHub Actions); it reacts to Git events. |
| GitEngine | The contract of an engine that follows Git events. |
| Service | An outside system a scenario drives (GitLab, GitHub, Argo Workflows): its contracts in `integration/service`, with their building blocks `lifecycle`, `expect` and `workspace`, and the built-in implementations in `builtin/*` (`gitlab`, `github`, `argo`). A built-in implementation is also called a provider. |
| Lifecycle | What a service keeps for one scenario: the worktree it edits, the runs it follows and what it must undo (`service/lifecycle`). |
| Driver | One scenario's repository and engine combined, as the vocabulary binds them; it also cleans up after the scenario. |
| State | One scenario's shared memory: values, files, the Git ref and the Workflow. Writable only while a step runs. |
| Scenario file | A file a scenario's steps and plugins share by name (its alias), as its path (`GetFile`/`SetFile`); a built-in step's download is one, and so is a file a plugin makes. It lives in the scenario's folder, inside its feature file's folder, inside the run's, and is removed when the scenario ends. |
| Toolkit | A scenario's built-in tool steps (downloads, checksums, archives, CI artifacts, files, packages, images, commands, containers), built on its Workspace, State and driver (`builtin.Toolkit`). They are not plugins. |
| Workspace | The building block that fetches a scenario's files into its folder: each source once, retried, size-capped (`integration/service/workspace`). |
| Role | The part of the State a component may touch (`RepositoryState`, `EngineState`, `CIState`, `FileState`, `ValueState`). |
| Git ref | The `GitRef` type: what the repository last produced: branch, SHA, event, merge request. |
| Workflow (run) | The pipeline or workflow execution the engine started or found. |
| Dynamic value | A `{{ … }}` template in a step, filled from the run context and the State before the method runs. |
| Run context | Read-only facts of the run: parameters, public configuration, repository, engine. |
| Extension | An out-of-process plugin adding sentences over gRPC, built with `plugin-sdk`. |
| Plugin | The process hosting an extension (go-plugin). |
| Protocol | What Sauron and a plugin agree on: the handshake, the generated gRPC code, the codec and trace propagation (`plugin-sdk/protocol`). |

## CI

`.github/workflows/ci.yaml` filters the changed paths and calls one workflow per module, each described in its module's README: `plugin-sdk.yaml`, `cli.yaml`, `integration-test.yaml`; and `docs.yaml`, which checks, builds and (from `main`) deploys the site, described in [docs/README.md](docs/README.md#workflow).

A change to `plugin-sdk/` or `.github/` runs all three; a change to `cli/` or `integration-test/` runs `cli.yaml` and then the integration tests, which run on the `linux_amd64` binary `cli.yaml` built and scanned. Every change runs `docs.yaml`, because the site's pages link to files anywhere in the tree; a documentation-only change (`**/*.md`) runs none of the other three.
