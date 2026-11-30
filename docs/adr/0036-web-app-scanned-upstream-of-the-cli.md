# ADR-0036: The web app is an upstream, scanned artifact of the CLI's build, behind one required `gate` check

Status: Accepted · Date: 2026-11-29 · Importance: CRITICAL

## Decision

- **`cli.yaml` calls `webapp.yaml`** as a reusable workflow. `webapp.yaml` lints, tests, builds and scans the web app and uploads the bundle (`webapp-bundle`); `cli.yaml` downloads it and runs `make -o webapp dist`, so Bun leaves the Go job.
- **Two SBOMs under one gate.** A CycloneDX SBOM from `bun.lock` (`make webapp/sbom`, dev dependencies left out) and one per Go binary (`make cli/sbom`) are scanned by Trivy (`make webapp/scan`, `make cli/scan`), failing on a HIGH or CRITICAL vulnerability, fixed or not. An SBOM that lists nothing fails. An exception is only an entry of `.trivyignore.yaml` with the advisory's id, a statement and an expiry at most 90 days ahead. No merged SBOM and no provenance before a release.
- **One `gate` job** in `ci.yaml` (`if: always()`, the only job that may use it) fails when any job it needs failed or was cancelled; it is the only required check of `main`, as `gate (pull_request)`. The job's name carries the event because a push to a branch with an open pull request starts a run that skips every job and passes at once: under one shared name that run would meet the requirement while the pull request's checks were still running.
- **Container images are pinned by digest,** as GitHub Actions are pinned by SHA.
- **The web app's tests own the bundle rules:** the Go `TestBundleLoadsNothingFromOutside` is deleted.
- **The root `Makefile` is in the path filters,** the commit is passed explicitly to the version stamp, and each scanning workflow downloads the Trivy database once.
- **No update bot** for now.

## Reason

- The CLI's job needed only the guard job, so a web app lint or test failure did not stop the binaries; the bundle was rebuilt once per target, four times, and the one `webapp.yaml` built was discarded.
- `react`, `react-dom` and the font packages ship inside the binary and were in no SBOM and no scan, and that gap was recorded nowhere. The gate could pass on an empty SBOM and had no exception policy.
- No job aggregated the results: a job skipped because its upstream failed looked like one skipped on purpose.
- `debian:trixie-slim` floated in six jobs, among them the one that builds the embedded bundle and the one that runs the scan.
- The Go bundle test skipped in CI, where no bundle exists, and repeated a rule the web app's test owns.
- A change to the root `Makefile` ran no workflow, the commit stamp fell back to `none` silently, and the run downloaded the database four times. The update bot is decided at the first release.
- Keeping two database downloads per run, one per scanning workflow, rather than one: not written down when it was decided.

## Consequences

- Rule: [CONSTITUTION.md](../../CONSTITUTION.md), pillar IX (the scan policy, images pinned by digest, `always()` only on `gate`) and [webapp/CONSTITUTION.md](../../webapp/CONSTITUTION.md), pillar I (the bundle).
- Fact: [README.md, CI](../../README.md#ci), [cli/README.md, CI](../../cli/README.md#ci) and [webapp/README.md, CI](../../webapp/README.md#ci); [ARCHITECTURE.md](../../ARCHITECTURE.md), "Shape at a glance".
- Site: [NFR-SUP-001](https://raitonbl.github.io/sauron/introduction/requirements/constraints/#nfr-sup-001) and [ADR-0022](https://raitonbl.github.io/sauron/architecture/decisions/#adr-0022).
- Making `gate` the only required check of `main` is a repository setting, outside the tree.
