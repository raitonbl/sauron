# Sauron

Sauron is a CLI that tests CI/CD workflows (GitHub, GitLab, Argo Workflows) with scenarios written in a closed Gherkin vocabulary. The product specification is the documentation site, https://raitonbl.github.io/sauron, built from [docs/](docs/README.md), which says how to read it locally.

The terms the documentation uses are in its [Glossary](https://raitonbl.github.io/sauron/reference/glossary/).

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

Follow [CONSTITUTION.md](CONSTITUTION.md), commit messages included ([pillar X](CONSTITUTION.md#x-documentation-and-decision-traceability)).

## Commands

Run them from the repo root; the root `Makefile` delegates `make <component>/<target>` to `<component>/Makefile` (`cli`, `plugin-sdk`, `integration-test`, `webapp`, `docs`), e.g. `make cli/build`, `make plugin-sdk/test`, `make integration-test/test`, `make webapp/build`, `make docs/build`. Each module's README lists its targets. `make cli/build` and `make cli/dist` build the bundle first (`make webapp/build`, which needs Bun); `make cli/compile`, `make cli/test` and `make cli/lint` do not.

## CI

`.github/workflows/ci.yaml` runs once per push, on any branch; a pull request shows the run of its head commit. It filters the changed paths and calls one workflow per module; what each workflow does is in its module's README. `webapp.yaml` and `cli.yaml` are each called twice, once per stage: the check stage (lint, tests, scans) starts at once, and the build stage waits only for what it reads or must not outrun. `docs.yaml` is called once, at once, and `pages.yaml` publishes the site it built. Every job runs on any runner labelled `Linux`, `X64`, in a container pinned by digest. A change to a Markdown file alone (`**/*.md`) runs only `docs.yaml`, and on `main` `pages.yaml`.

| A change to | Runs |
|---|---|
| `plugin-sdk/`, the root `Makefile` or `.github/` | `plugin-sdk.yaml`, `docs.yaml` and the check stages of `webapp.yaml` and `cli.yaml` in parallel; the build stage of `webapp.yaml` after its checks; the build stage of `cli.yaml` after `plugin-sdk.yaml`, the web app's build and its own checks; then `integration-test.yaml` and, on `main`, `pages.yaml` |
| `cli/`, `webapp/`, `integration-test/` or `.trivyignore.yaml` | the same, without `plugin-sdk.yaml` |
| anything else | `docs.yaml`, then, on `main`, `pages.yaml` |

- `webapp.yaml` builds the bundle only once its lint, tests and scan passed, and uploads it as `webapp-bundle`; `cli.yaml`'s build downloads it into every binary and never rebuilds it.
- `integration-test.yaml` runs on the `linux_amd64` binary `cli.yaml` built and scanned.
- Every change runs `docs.yaml` at once: it compiles the CLI from the tree to generate the site's vocabulary and reference documents, and checks and builds the site from them in one job. On `main`, `pages.yaml` publishes that site after `cli.yaml`'s build stage when that runs, so no site is published from a tree whose CLI is red. Every change runs it because its checker reads files anywhere in the tree (the links the READMEs, CONSTITUTION files, `AGENTS.md`, `ARCHITECTURE.md` and `DECISIONS.md` make into the site, the `.proto` contract and `cli/package.json`).

A push to `main` is a release. On `main`, `ci.yaml` runs every module's workflow, whatever changed, with the version suffix `RELEASE`; once they all passed, its `release` job runs `make cli/release-assets`, tags the commit `v<version>`, `<version>` being `cli/package.json`'s, and creates the GitHub Release `<version>-RELEASE` (`1.0.0-RELEASE` for `v1.0.0`). A version already tagged is skipped, and the run stays green: bump `cli/package.json`'s version to release again. Its assets are the four binaries, `sauron-<version>-RELEASE-<os>_<arch>`, their SBOMs, `sauron-<version>-RELEASE-<os>_<arch>.cdx.json`, the Claude skill, `sauron-cli-project-management-<version>-RELEASE.zip`, and `SHA256SUMS` over them.

The `gate` job is the one check to require on `main`, under the name `ci / gate` ([CONSTITUTION.md, pillar IX](CONSTITUTION.md#ix-build-cicd-and-supply-chain-security)). It fails when a job it needs failed or was cancelled, and passes a job skipped on purpose.
