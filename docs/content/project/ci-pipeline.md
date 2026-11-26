+++
title = "CI pipeline"
description = "Which change runs which CI workflow, the jobs of each module and the tool versions CI pins."
weight = 3

[extra]
kind = "narrative"
audience = ["developer"]
level = "reference"
+++

`ci.yaml` filters the paths a change touches and calls one workflow for each module that needs checking. {{ <ref id="ADR-0022" /> }} records the pinned tools and actions, the static binaries, the SBOM and the vulnerability gate.

## Which change runs what

| Change | Runs |
|---|---|
| `plugin-sdk/` or `.github/` | all three module workflows |
| `cli/` or `integration-test/` | the CLI workflow, then the integration tests |
| documentation only (`**/*.md`) | none of the three module workflows |
| any change | the documentation workflow, because the site's pages link to files anywhere in the tree |

## The jobs of each workflow

| Workflow | Jobs |
|---|---|
| CLI | lint, with a tidy check; tests on Ubuntu and macOS; static binaries for macOS and Linux on amd64 and arm64, cross-compiled on Ubuntu; a CycloneDX SBOM per binary, scanned with trivy, where a known HIGH or CRITICAL vulnerability fails the job |
| Plugin SDK | lint, with a tidy check; test, with coverage; proto drift (`make proto`, then no diff) |
| Integration tests | after the CLI workflow, on Ubuntu, on the `linux_amd64` binary it built and scanned; started on its own from the Actions tab, they build the CLI first |
| Documentation | `check`, `diagrams`, `build` and, on `main` only, `deploy` to GitHub Pages |

The macOS binaries are not signed yet; the [Roadmap](@/project/roadmap.md) lists it.

## Pinned versions

| Tool | Pin | Used by |
|---|---|---|
| golangci-lint | 2.14.0 | CLI and Plugin SDK lint |
| trivy | 0.76.2 | CLI scan |
| buf | 1.50.0, through `go run` | Plugin SDK proto |
| Zola | 0.23.6 | the site's `build`, `serve` and `check` |
| PlantUML image | 1.2026.10, by digest | the site's `diagrams`, so one image renders the same bytes on every machine |

The targets that use golangci-lint, trivy or Zola refuse another version. GitHub Actions are pinned by SHA.

## Reproduce a job

Each job runs a Make target, which you run from the root of Sauron's source tree as `make <module>/<target>`, for example `make docs/check`. Three jobs check more than their target, so their target alone does not reproduce every failure:

- The CLI and Plugin SDK lint jobs also check that `go.mod` and `go.sum` are tidy.
- `diagrams` runs `make docs/diagrams`, then fails when a rendered SVG differs from the committed one.
- The integration tests run the binary `make cli/build` produces, so you build it first.

{% <deep title="Exact rules"> %}
- [CI in the root README](https://github.com/Delfimarime/sauron/blob/main/README.md#ci): which change runs which workflow.
- [CI in the CLI README](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#ci), [in the Plugin SDK README](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#ci) and [in the integration tests README](https://github.com/Delfimarime/sauron/blob/main/integration-test/README.md#ci): each module's jobs.
- [Workflow in the Docs README](https://github.com/Delfimarime/sauron/blob/main/docs/README.md#workflow): the documentation jobs, and its [Pinned versions](https://github.com/Delfimarime/sauron/blob/main/docs/README.md#pinned-versions): the site's tools.
- [Tooling and CI](https://github.com/Delfimarime/sauron/blob/main/CONSTITUTION.md#tooling-and-ci): the pins, the one target per job and the SHA rule.
{% </deep> %}
