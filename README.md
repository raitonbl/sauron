# Sauron

Sauron is a CLI that tests CI/CD workflows (GitHub, GitLab, Argo Workflows) with scenarios written in a closed Gherkin vocabulary. The product specification is the documentation site, https://delfimarime.github.io/sauron, built from [docs/](docs/README.md). Until GitHub Pages is enabled for the repository that address serves nothing: read the pages with `make docs/serve`, or in their source, `docs/content/<path>.md`.

The terms the documentation uses are in its [Concepts](https://delfimarime.github.io/sauron/introduction/concepts/#glossary).

The rules the code follows are in [CONSTITUTION.md](CONSTITUTION.md).

## Modules

A monorepo of three independent Go 1.27 modules. Each has its own README (what it holds and how it works) and CONSTITUTION (the rules that add to the root ones):

| Module | README | CONSTITUTION |
|---|---|---|
| `cli/` (`github.com/delfimarime/sauron/cli`) | [cli/README.md](cli/README.md): the `sauron` binary: its layout, `make cli/*`, its architecture, `cli.yaml`, and where on the site its commands and flags, configuration, language, report and telemetry are | [cli/CONSTITUTION.md](cli/CONSTITUTION.md): layering and depguard, configuration, fx wiring, command and use-case shape, binding sentences, provider rules, the CLI's tests and mocks |
| `plugin-sdk/` (`github.com/delfimarime/sauron/plugin-sdk`) | [plugin-sdk/README.md](plugin-sdk/README.md): the SDK's packages and what each holds, the protobuf contracts and their generation, `make plugin-sdk/*` and `plugin-sdk.yaml`; building a plugin and the plugin contract are on the site | [plugin-sdk/CONSTITUTION.md](plugin-sdk/CONSTITUTION.md): the SDK's layout, its depguard rules, generated code |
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

## CI

`.github/workflows/ci.yaml` filters the changed paths and calls one workflow per module, each described in its module's README: `plugin-sdk.yaml`, `cli.yaml`, `integration-test.yaml`; and `docs.yaml`, which checks, builds and (from `main`) deploys the site, described in [docs/README.md](docs/README.md#workflow).

A change to `plugin-sdk/` or `.github/` runs all three; a change to `cli/` or `integration-test/` runs `cli.yaml` and then the integration tests, which run on the `linux_amd64` binary `cli.yaml` built and scanned. Every change runs `docs.yaml`, because the site's checker reads files anywhere in the tree (the links the READMEs, CONSTITUTION files and `AGENTS.md` make into the site, the `.proto` contract and `cli/package.json`), and the build generates the vocabulary documents with the CLI built from the tree; a documentation-only change (`**/*.md`) runs none of the other three.
