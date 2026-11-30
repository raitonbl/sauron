# Decisions

One line per decision; the record holds the detail. A number is taken here, once, for either home.

Product and system records are on the documentation site; engineering records, and any record still Proposed, are under [docs/adr/](docs/adr/), unpublished. How a record is written, in either home, is in [docs/CONSTITUTION.md](docs/CONSTITUTION.md). Importance `CRITICAL` marks a decision that binds every change in its area (a boundary, the security chain, the supply chain); any other is `normal`.

| ID | Importance | Status | Date | Decision | Record |
|---|---|---|---|---|---|
| ADR-0037 | normal | Accepted | 2026-11-29 | One index over two homes of decision records, rewritten in place until the first release | [docs/adr/0037-decision-records.md](docs/adr/0037-decision-records.md) |
| ADR-0036 | CRITICAL | Accepted | 2026-11-29 | The web app is an upstream, scanned artifact of the CLI's build, behind one required `gate` check | [docs/adr/0036-web-app-scanned-upstream-of-the-cli.md](docs/adr/0036-web-app-scanned-upstream-of-the-cli.md) |
| ADR-0035 | normal | Accepted | 2026-11-29 | Measure before optimising: a change justified by performance carries its measurement | [docs/adr/0035-measure-before-optimising.md](docs/adr/0035-measure-before-optimising.md) |
| ADR-0034 | normal | Accepted | 2026-11-29 | One vocabulary: an execution is the scheduler's, a run is the runner's | [docs/adr/0034-one-vocabulary-for-run-and-execution.md](docs/adr/0034-one-vocabulary-for-run-and-execution.md) |
| ADR-0033 | normal | Accepted | 2026-11-29 | Every command exits 0, 1, 2 or 130, decided by one function | [docs/adr/0033-exit-statuses.md](docs/adr/0033-exit-statuses.md) |
| ADR-0032 | CRITICAL | Accepted | 2026-11-29 | `cmd` is the only composition root, and every package offers one `NewFxOption` | [docs/adr/0032-cmd-is-the-only-composition-root.md](docs/adr/0032-cmd-is-the-only-composition-root.md) |
| ADR-0030 | normal | Accepted | 2026-11-29 | Executions and the server end through one stop, one owner of the signals and a bounded graph stop that leaves no step's program behind | [docs/adr/0030-ending-executions-and-the-server.md](docs/adr/0030-ending-executions-and-the-server.md) |
| ADR-0029 | normal | Accepted | 2026-11-29 | Rules live in pillar constitutions enforced by the linters already run, the architecture in one lean overview, and the agents' instructions in one file | [docs/adr/0029-rules-and-documents.md](docs/adr/0029-rules-and-documents.md) |
| ADR-0028 | normal | Accepted | 2026-11-29 | Executions are unbounded until a measurement shows a cost, and plugin processes are never shared between executions | [docs/adr/0028-executions-unbounded-plugins-unshared.md](docs/adr/0028-executions-unbounded-plugins-unshared.md) |
| ADR-0010 | normal | Accepted | 2026-11-29 | Scenarios bounded per process and per run, groups in order | [ADR-0010 on the site](https://raitonbl.github.io/sauron/architecture/containers/sauron-cli/design-decisions/#adr-0010) |
| ADR-0031 | normal | Accepted | 2026-11-28 | The service layer keeps no run result: the final state comes from the fold, and the contracts hold only what more than the runner uses | [docs/adr/0031-service-surface.md](docs/adr/0031-service-surface.md) |
| ADR-0027 | CRITICAL | Accepted | 2026-11-28 | The scheduler runs many executions, the runner one plan, and they stay apart behind `Runner.Run` | [docs/adr/0027-scheduler-and-runner-kept-apart.md](docs/adr/0027-scheduler-and-runner-kept-apart.md) |
| ADR-0024 | normal | Accepted | 2026-11-26 | Telemetry stays local: no network export | [ADR-0024 on the site](https://raitonbl.github.io/sauron/architecture/containers/sauron-cli/design-decisions/#adr-0024) |
| ADR-0005 | normal | Accepted | 2026-11-26 | Plugins declare their sentences and settings before they are configured | [ADR-0005 on the site](https://raitonbl.github.io/sauron/architecture/decisions/#adr-0005) |
| ADR-0023 | normal | Accepted | 2026-11-25 | Engine facts recorded as soon as known | [ADR-0023 on the site](https://raitonbl.github.io/sauron/architecture/containers/sauron-cli/design-decisions/#adr-0023) |
| ADR-0025 | normal | Accepted | 2026-11-24 | The host's registry configuration reused; no package clients run | [ADR-0025 on the site](https://raitonbl.github.io/sauron/architecture/containers/sauron-cli/design-decisions/#adr-0025) |
| ADR-0016 | normal | Accepted | 2026-11-24 | Graceful interruption: drain, cancel, kill | [ADR-0016 on the site](https://raitonbl.github.io/sauron/architecture/containers/sauron-cli/design-decisions/#adr-0016) |
| ADR-0014 | CRITICAL | Accepted | 2026-11-24 | Secrets masked at every output | [ADR-0014 on the site](https://raitonbl.github.io/sauron/architecture/containers/sauron-cli/design-decisions/#adr-0014) |
| ADR-0013 | normal | Accepted | 2026-11-24 | A per-scenario report with its own traces and logs | [ADR-0013 on the site](https://raitonbl.github.io/sauron/architecture/containers/sauron-cli/design-decisions/#adr-0013) |
| ADR-0012 | normal | Accepted | 2026-11-24 | Event-driven run reporting | [ADR-0012 on the site](https://raitonbl.github.io/sauron/architecture/containers/sauron-cli/design-decisions/#adr-0012) |
| ADR-0011 | normal | Accepted | 2026-11-24 | Results for scripts in a versioned report directory | [ADR-0011 on the site](https://raitonbl.github.io/sauron/architecture/decisions/#adr-0011) |
| ADR-0009 | normal | Accepted | 2026-11-24 | Parallel execution with ordered groups | [ADR-0009 on the site](https://raitonbl.github.io/sauron/architecture/containers/sauron-cli/design-decisions/#adr-0009) |
| ADR-0017 | normal | Accepted | 2026-11-23 | Scenario files on disk, one folder per scenario | [ADR-0017 on the site](https://raitonbl.github.io/sauron/architecture/containers/sauron-cli/design-decisions/#adr-0017) |
| ADR-0021 | normal | Accepted | 2026-11-22 | A versioned, strict configuration | [ADR-0021 on the site](https://raitonbl.github.io/sauron/architecture/decisions/#adr-0021) |
| ADR-0019 | normal | Accepted | 2026-11-22 | Custom types belong to the configuration | [ADR-0019 on the site](https://raitonbl.github.io/sauron/architecture/decisions/#adr-0019) |
| ADR-0018 | normal | Accepted | 2026-11-22 | A discoverable vocabulary: a versioned document and a page of the web app | [ADR-0018 on the site](https://raitonbl.github.io/sauron/architecture/decisions/#adr-0018) |
| ADR-0015 | CRITICAL | Accepted | 2026-11-22 | Plugins are isolated from Sauron's secrets | [ADR-0015 on the site](https://raitonbl.github.io/sauron/architecture/decisions/#adr-0015) |
| ADR-0008 | CRITICAL | Accepted | 2026-11-22 | A layered CLI whose service layer binds scenarios through one contract | [ADR-0008 on the site](https://raitonbl.github.io/sauron/architecture/containers/sauron-cli/design-decisions/#adr-0008) |
| ADR-0006 | normal | Accepted | 2026-11-22 | Built-in capabilities | [ADR-0006 on the site](https://raitonbl.github.io/sauron/architecture/containers/sauron-cli/design-decisions/#adr-0006) |
| ADR-0004 | CRITICAL | Accepted | 2026-11-22 | A gRPC-based plugin system | [ADR-0004 on the site](https://raitonbl.github.io/sauron/architecture/decisions/#adr-0004) |
| ADR-0003 | normal | Accepted | 2026-11-22 | Environment-neutral scenarios: the configuration chooses where and how | [ADR-0003 on the site](https://raitonbl.github.io/sauron/architecture/decisions/#adr-0003) |
| ADR-0002 | CRITICAL | Accepted | 2026-11-22 | A separate plugin SDK, versioned on its own | [ADR-0002 on the site](https://raitonbl.github.io/sauron/architecture/decisions/#adr-0002) |
| ADR-0026 | normal | Accepted | 2026-11-18 | Gherkin as the scenario language | [ADR-0026 on the site](https://raitonbl.github.io/sauron/architecture/decisions/#adr-0026) |
| ADR-0022 | CRITICAL | Accepted | 2026-11-18 | A verifiable supply chain; tested on Linux, macOS binaries built and not tested (decision 24) | [ADR-0022 on the site](https://raitonbl.github.io/sauron/architecture/decisions/#adr-0022) |
| ADR-0001 | normal | Accepted | 2026-11-18 | A built-in vocabulary, extended only by plugins | [ADR-0001 on the site](https://raitonbl.github.io/sauron/architecture/decisions/#adr-0001) |
