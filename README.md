# Sauron

Sauron is a CLI that tests CI/CD workflows (GitHub, GitLab, Argo Workflows) with scenarios written in a closed Gherkin vocabulary. The product specification is the documentation site, https://raitonbl.github.io/sauron, built from [docs/](docs/README.md). Until GitHub Pages is enabled for the repository that address serves nothing: read the pages with `make docs/serve`, or in their source, `docs/content/<path>.md`.

The terms the documentation uses are in its [Concepts](https://raitonbl.github.io/sauron/introduction/concepts/#glossary).

The rules the code follows are in [CONSTITUTION.md](CONSTITUTION.md).

## Modules

A monorepo of three independent Go 1.27 modules and the web app. Each has its own README (what it holds and how it works) and CONSTITUTION (the rules that add to the root ones):

| Module | README | CONSTITUTION |
|---|---|---|
| `cli/` (`github.com/raitonbl/sauron/cli`) | [cli/README.md](cli/README.md): the `sauron` binary: its layout, `make cli/*`, its architecture, `cli.yaml`, and where on the site its commands and flags, configuration, language, report and telemetry are | [cli/CONSTITUTION.md](cli/CONSTITUTION.md): layering and depguard, configuration, fx wiring, command and use-case shape, binding sentences, provider rules, the CLI's tests and mocks |
| `plugin-sdk/` (`github.com/raitonbl/sauron/plugin-sdk`) | [plugin-sdk/README.md](plugin-sdk/README.md): the SDK's packages and what each holds, the protobuf contracts and their generation, `make plugin-sdk/*` and `plugin-sdk.yaml`; building a plugin and the plugin contract are on the site | [plugin-sdk/CONSTITUTION.md](plugin-sdk/CONSTITUTION.md): the SDK's layout, its depguard rules, generated code |
| `integration-test/` (`github.com/raitonbl/sauron/integration-test`) | [integration-test/README.md](integration-test/README.md): what it checks and how, `testdata/`, running it, `integration-test.yaml` | [integration-test/CONSTITUTION.md](integration-test/CONSTITUTION.md): black box only, test data layout |

The web app is not a Go module:

| Component | README | CONSTITUTION |
|---|---|---|
| `webapp/` | [webapp/README.md](webapp/README.md): the React source of the pages `sauron` serves, its architecture, `make webapp/*`, the bundle and `webapp.yaml` | [webapp/CONSTITUTION.md](webapp/CONSTITUTION.md): the bundle loads nothing from outside, decoders and live state, components, masking, its tests |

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

  webapp ──builds into──► cli/internal/server/webapp/static ──go:embed──► cli
```

- `cli` builds against the sibling `plugin-sdk` through the `replace` in `cli/go.mod`.
- A plugin is a separate binary built with `plugin-sdk`; Sauron starts it and talks to it over the protocol `plugin-sdk/protocol` defines.
- `cli` embeds the bundle `make webapp/build` writes; without it `sauron` serves a placeholder page.
- `integration-test` imports neither: it runs the `sauron` binary `make cli/build` produces.

## Repository layout

There is no `go.work`: it is git-ignored, so create one locally if your IDE needs it.

- `cli/`, `plugin-sdk/`, `integration-test/`: the modules above.
- `webapp/`: the web app's source: [webapp/README.md](webapp/README.md) and [webapp/CONSTITUTION.md](webapp/CONSTITUTION.md).
- `docs/`: the documentation site (Zola): [docs/README.md](docs/README.md) and [docs/CONSTITUTION.md](docs/CONSTITUTION.md).
- `Makefile`: delegates to the modules and `webapp` (see [Commands](#commands)).
- `.github/workflows/`: `ci.yaml`, one workflow per module, `webapp.yaml` and `docs.yaml` (see [CI](#ci)).

## Commands

Run them from the repo root; the root `Makefile` delegates `make <component>/<target>` to `<component>/Makefile` (`cli`, `plugin-sdk`, `integration-test`, `webapp`, `docs`), e.g. `make cli/build`, `make plugin-sdk/test`, `make integration-test/test`, `make webapp/build`, `make docs/build`. Each module's README lists its targets, and [docs/README.md](docs/README.md#commands) the site's. `make cli/build` and `make cli/dist` build the bundle first (`make webapp/build`, which needs Bun); `make cli/compile`, `make cli/test` and `make cli/lint` do not.

## CI

`.github/workflows/ci.yaml` filters the changed paths and calls one workflow per module, each described in its module's README: `plugin-sdk.yaml`, `cli.yaml`, `webapp.yaml`, `integration-test.yaml`; and `docs.yaml`, which checks, builds and (from `main`) deploys the site, described in [docs/README.md](docs/README.md#workflow). Every job runs on the self-hosted runners labelled `self-hosted`, `Linux`, `X64`.

A change to `plugin-sdk/` or `.github/` runs all four; a change to `webapp/` runs `webapp.yaml`, then `cli.yaml` (which builds the bundle into the binary) and the integration tests; a change to `cli/` or `integration-test/` runs `cli.yaml` and then the integration tests, which run on the `linux_amd64` binary `cli.yaml` built and scanned. Every change runs `docs.yaml`, because the site's checker reads files anywhere in the tree (the links the READMEs, CONSTITUTION files and `AGENTS.md` make into the site, the `.proto` contract and `cli/package.json`), and the build generates the vocabulary documents with the CLI built from the tree; a documentation-only change (`**/*.md`) runs none of the other four.
