# Sauron

Sauron is a CLI that tests CI/CD workflows (GitHub, GitLab, Argo Workflows) with scenarios written in a closed Gherkin vocabulary. The product specification is the documentation site, https://raitonbl.github.io/sauron, built from [docs/](docs/README.md). Until GitHub Pages is enabled for the repository that address serves nothing: read the pages with `make docs/serve`, or in their source, `docs/content/<path>.md`.

The terms the documentation uses are in its [Concepts](https://raitonbl.github.io/sauron/introduction/concepts/#glossary).

## Modules

Three independent Go 1.27 modules, the web app and the documentation site. Each has its own README (what it holds and how it works) and CONSTITUTION (the rules that add to the root ones). How they fit together is in [ARCHITECTURE.md](ARCHITECTURE.md), the rules in [CONSTITUTION.md](CONSTITUTION.md) and why each choice was made in [DECISIONS.md](DECISIONS.md).

| Module | What it is | README | CONSTITUTION |
|---|---|---|---|
| `cli/` | The `sauron` binary (`github.com/raitonbl/sauron/cli`) | [cli/README.md](cli/README.md) | [cli/CONSTITUTION.md](cli/CONSTITUTION.md) |
| `plugin-sdk/` | What a plugin author imports and what Sauron and a plugin agree on (`github.com/raitonbl/sauron/plugin-sdk`) | [plugin-sdk/README.md](plugin-sdk/README.md) | [plugin-sdk/CONSTITUTION.md](plugin-sdk/CONSTITUTION.md) |
| `integration-test/` | Black-box tests of the built binary (`github.com/raitonbl/sauron/integration-test`) | [integration-test/README.md](integration-test/README.md) | [integration-test/CONSTITUTION.md](integration-test/CONSTITUTION.md) |
| `webapp/` | The React source of the pages `sauron` serves, built into the bundle the CLI embeds; not a Go module | [webapp/README.md](webapp/README.md) | [webapp/CONSTITUTION.md](webapp/CONSTITUTION.md) |
| `docs/` | The documentation site (Zola): the product specification and the user-facing facts; not a Go module | [docs/README.md](docs/README.md) | [docs/CONSTITUTION.md](docs/CONSTITUTION.md) |

There is no `go.work`: it is git-ignored, so create one locally if your IDE needs it. The root `Makefile` delegates to the modules (see [Commands](#commands)); `.github/workflows/` holds `ci.yaml`, one workflow per module and `docs.yaml` (see [CI](#ci)); `.trivyignore.yaml` holds the exceptions to the vulnerability gate.

## Contributing

The rules are in [CONSTITUTION.md](CONSTITUTION.md); commits follow Conventional Commits, as its [pillar X](CONSTITUTION.md#x-documentation-and-decision-traceability) says.

## Commands

Run them from the repo root; the root `Makefile` delegates `make <component>/<target>` to `<component>/Makefile` (`cli`, `plugin-sdk`, `integration-test`, `webapp`, `docs`), e.g. `make cli/build`, `make plugin-sdk/test`, `make integration-test/test`, `make webapp/build`, `make docs/build`. Each module's README lists its targets, and [docs/README.md](docs/README.md#commands) the site's. `make cli/build` and `make cli/dist` build the bundle first (`make webapp/build`, which needs Bun); `make cli/compile`, `make cli/test` and `make cli/lint` do not.

## CI

`.github/workflows/ci.yaml` filters the changed paths and calls the workflows below, each described in its module's README: `plugin-sdk.yaml`, `webapp.yaml`, `cli.yaml`, `integration-test.yaml` and `docs.yaml`, which checks, builds and (from `main`) deploys the site, described in [docs/README.md](docs/README.md#workflow). `webapp.yaml` is the web app's lint, tests, bundle and scan ([webapp/README.md](webapp/README.md#ci)). Every job runs on the self-hosted runners labelled `self-hosted`, `Linux`, `X64`, in a container pinned by digest.

A change to `plugin-sdk/`, the root `Makefile` or `.github/` runs `plugin-sdk.yaml`; a change to any of those, to `cli/`, `webapp/`, `integration-test/` or `.trivyignore.yaml` runs `webapp.yaml`, in parallel with `plugin-sdk.yaml`, then `cli.yaml` once both pass (or `plugin-sdk.yaml` was not needed), which builds the web app's bundle into the binaries, and then the integration tests, which run on the `linux_amd64` binary `cli.yaml` built and scanned. Every change runs `docs.yaml`, after `cli.yaml` passes when that runs (the site's vocabulary documents come from the CLI), because the site's checker reads files anywhere in the tree (the links the READMEs, CONSTITUTION files, `AGENTS.md`, `ARCHITECTURE.md` and `DECISIONS.md` make into the site, the `.proto` contract and `cli/package.json`), and the build generates the vocabulary documents with the CLI built from the tree; a documentation-only change (`**/*.md`) runs none of the others.

The `gate` job is the one check to require on `main`, under the name `ci / gate (pull_request)`: the job is named after its event, so the push run of a branch with an open pull request, which skips everything, cannot meet the requirement while the pull request's run is still going. It runs whatever happened above, fails when a job it needs failed or was cancelled, and passes a job skipped on purpose.
