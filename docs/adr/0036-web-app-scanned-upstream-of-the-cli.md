# ADR-0036: The web app is an upstream, scanned artifact of the CLI's build, behind one required check

Status: Accepted · Date: 2026-11-29 · Importance: CRITICAL

## Decision

- **The CLI's workflow calls the web app's workflow** as a reusable workflow. The web app's workflow lints, tests, builds and scans the web app and uploads the bundle. The CLI's workflow downloads the bundle and builds the binaries without rebuilding it, so Bun leaves the Go job.
- **Two SBOMs under one gate.** One CycloneDX SBOM covers the web app's locked dependencies, dev dependencies left out, and one covers each Go binary. Trivy scans them and fails on a HIGH or CRITICAL vulnerability, fixed or not. An SBOM that lists nothing fails. An exception is only an entry of Trivy's ignore file with the advisory's id, a statement and an expiry at most 90 days ahead. No merged SBOM and no provenance before a release.
- **One aggregating job** in the routing workflow fails when any job it needs failed or was cancelled. It is the only job that runs whatever its needs did, and the only required check of `main`, under a name that carries the event. The name carries the event because a push to a branch with an open pull request starts a run that skips every job and passes at once. Under one shared name, that run would meet the requirement while the pull request's checks were still running.
- **Container images are pinned by digest,** as GitHub Actions are pinned by SHA.
- **The web app's tests own the bundle rules:** the Go test that repeated them is deleted.
- **A change to the root Make rules runs the checks,** the commit is passed explicitly to the version stamp, and each scanning workflow downloads the Trivy database once.
- **No update bot** for now.

## Reason

- The CLI's job waited only for the routing job, so a web app lint or test failure did not stop the binaries. The bundle was rebuilt once per target, four times, and the one the web app's workflow built was discarded.
- `react`, `react-dom` and the font packages ship inside the binary and were in no SBOM and no scan, and that gap was recorded nowhere. The gate could pass on an empty SBOM and had no exception policy.
- No job aggregated the results: a job skipped because its upstream failed looked like one skipped on purpose.
- The Debian trixie-slim image floated in six jobs, among them the one that builds the embedded bundle and the one that runs the scan.
- The Go bundle test skipped in CI, where no bundle exists, and repeated a rule the web app's test owns.
- A change to the root Make rules ran no workflow, the commit stamp silently fell back to a placeholder, and the run downloaded the database four times. The update bot is decided at the first release.
- Keeping two database downloads per run, one per scanning workflow, rather than one: not written down when it was decided.

## Consequences

- Nothing merges into `main` unless the one aggregating check passes. It fails on a vulnerable or empty SBOM of the binary or the bundle, and on any failed or cancelled job.
- Making the aggregating job the only required check of `main` is a repository setting, outside the tree.
- Published: [NFR-SUP-001](https://raitonbl.github.io/sauron/specification/requirements/constraints/#nfr-sup-001) and [ADR-0022](https://raitonbl.github.io/sauron/specification/decisions/#adr-0022).
