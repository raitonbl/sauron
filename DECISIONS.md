# Decisions

One line per decision; the record holds the detail. A number is taken here, once, for either home.

Product and system records are on the documentation site, linked from their rows. Engineering records, and any record still Proposed, are unpublished: each is the file `docs/adr/NNNN-<slug>.md` of its number. How a record is written, in either home, is a rule of the documentation module's CONSTITUTION, under "ADR or not". Importance `CRITICAL` marks a decision that binds every change in its area (a boundary, the security chain, the supply chain); any other is `normal`.

| ID | Importance | Status | Date | Decision | Record |
|---|---|---|---|---|---|
| ADR-0041 | CRITICAL | Proposed | 2026-12-02 | The CLI's modules meet only through each other's services | unpublished |
| ADR-0040 | CRITICAL | Proposed | 2026-12-02 | Projects from Git repositories are cloned and fetched with the host's git | unpublished |
| ADR-0039 | normal | Accepted | 2026-11-30 | The web API's contract is one hand-written OpenAPI document that the tests hold the samples to | unpublished |
| ADR-0038 | normal | Proposed | 2026-12-02 | Every project lives in Sauron's home, one folder per project | unpublished |
| ADR-0037 | normal | Accepted | 2026-11-29 | One index over two homes of decision records, rewritten in place until the first release | unpublished |
| ADR-0036 | CRITICAL | Accepted | 2026-11-29 | The web app is an upstream, scanned artifact of the CLI's build, behind one required check | unpublished |
| ADR-0035 | normal | Accepted | 2026-11-29 | Measure before optimising: a change justified by performance carries its measurement | unpublished |
| ADR-0034 | normal | Accepted | 2026-11-29 | One vocabulary: an execution is the scheduler's, a run is the runner's | unpublished |
| ADR-0033 | normal | Accepted | 2026-11-29 | Every command exits 0, 1, 2 or 130, decided by one function | unpublished |
| ADR-0032 | CRITICAL | Accepted | 2026-11-29 | The command layer is the only composition root, and every package offers one Fx entry point | unpublished |
| ADR-0030 | normal | Accepted | 2026-11-29 | Executions and the server end through one stop, one owner of the signals and a bounded graph stop that leaves no step's program behind | unpublished |
| ADR-0029 | normal | Accepted | 2026-11-29 | Rules live in pillar constitutions enforced by the linters already run, the architecture in one lean overview, and the agents' instructions in one file | unpublished |
| ADR-0028 | normal | Accepted | 2026-11-29 | Executions are unbounded until a measurement shows a cost, and plugin processes are never shared between executions | unpublished |
| ADR-0010 | normal | Accepted | 2026-11-29 | Scenarios bounded per process and per run, groups in order | [ADR-0010 on the site](https://raitonbl.github.io/sauron/specification/decisions/sauron-cli/#adr-0010) |
| ADR-0031 | normal | Proposed | 2026-12-02 | An execution keeps only its outcome, derived once from its events, and each project keeps a bounded history in Sauron's home | unpublished |
| ADR-0027 | CRITICAL | Accepted | 2026-11-28 | The scheduler runs many executions, the runner one plan, and they stay apart behind one run call | unpublished |
| ADR-0024 | normal | Accepted | 2026-11-26 | Telemetry stays local: no network export | [ADR-0024 on the site](https://raitonbl.github.io/sauron/specification/decisions/sauron-cli/#adr-0024) |
| ADR-0005 | normal | Accepted | 2026-11-26 | Plugins declare their sentences and settings before they are configured | [ADR-0005 on the site](https://raitonbl.github.io/sauron/specification/decisions/#adr-0005) |
| ADR-0023 | normal | Accepted | 2026-11-25 | Engine facts recorded as soon as known | [ADR-0023 on the site](https://raitonbl.github.io/sauron/specification/decisions/sauron-cli/#adr-0023) |
| ADR-0025 | normal | Accepted | 2026-11-24 | The host's registry configuration reused; no package clients run | [ADR-0025 on the site](https://raitonbl.github.io/sauron/specification/decisions/sauron-cli/#adr-0025) |
| ADR-0016 | normal | Accepted | 2026-11-24 | Graceful interruption: drain, cancel, kill | [ADR-0016 on the site](https://raitonbl.github.io/sauron/specification/decisions/sauron-cli/#adr-0016) |
| ADR-0014 | CRITICAL | Accepted | 2026-11-24 | Secrets masked at every output | [ADR-0014 on the site](https://raitonbl.github.io/sauron/specification/decisions/sauron-cli/#adr-0014) |
| ADR-0013 | normal | Accepted | 2026-11-24 | A per-scenario report with its own traces and logs | [ADR-0013 on the site](https://raitonbl.github.io/sauron/specification/decisions/sauron-cli/#adr-0013) |
| ADR-0012 | normal | Accepted | 2026-11-24 | Event-driven run reporting | [ADR-0012 on the site](https://raitonbl.github.io/sauron/specification/decisions/sauron-cli/#adr-0012) |
| ADR-0011 | normal | Proposed | 2026-12-02 | Every run writes a versioned report directory, and the web app keeps it as the execution's report | [ADR-0011 on the site](https://raitonbl.github.io/sauron/specification/decisions/#adr-0011) |
| ADR-0009 | normal | Accepted | 2026-11-24 | Parallel execution with ordered groups | [ADR-0009 on the site](https://raitonbl.github.io/sauron/specification/decisions/sauron-cli/#adr-0009) |
| ADR-0017 | normal | Accepted | 2026-11-23 | Scenario files on disk, one folder per scenario | [ADR-0017 on the site](https://raitonbl.github.io/sauron/specification/decisions/sauron-cli/#adr-0017) |
| ADR-0021 | normal | Accepted | 2026-11-22 | A versioned, strict configuration | [ADR-0021 on the site](https://raitonbl.github.io/sauron/specification/decisions/#adr-0021) |
| ADR-0019 | normal | Proposed | 2026-12-02 | A custom type applies where it is defined: the configuration everywhere, a project's to its parameters, a plugin's to its own expressions | [ADR-0019 on the site](https://raitonbl.github.io/sauron/specification/decisions/#adr-0019) |
| ADR-0018 | normal | Accepted | 2026-11-22 | Versioned documents from the binary: the vocabulary, the commands and the configuration keys | [ADR-0018 on the site](https://raitonbl.github.io/sauron/specification/decisions/#adr-0018) |
| ADR-0015 | CRITICAL | Accepted | 2026-11-22 | Plugins are isolated from Sauron's secrets | [ADR-0015 on the site](https://raitonbl.github.io/sauron/specification/decisions/#adr-0015) |
| ADR-0008 | CRITICAL | Accepted | 2026-11-22 | A layered CLI whose service layer binds scenarios through one contract | [ADR-0008 on the site](https://raitonbl.github.io/sauron/specification/decisions/sauron-cli/#adr-0008) |
| ADR-0006 | normal | Accepted | 2026-11-22 | Built-in capabilities | [ADR-0006 on the site](https://raitonbl.github.io/sauron/specification/decisions/sauron-cli/#adr-0006) |
| ADR-0004 | CRITICAL | Accepted | 2026-11-22 | A gRPC-based plugin system | [ADR-0004 on the site](https://raitonbl.github.io/sauron/specification/decisions/#adr-0004) |
| ADR-0003 | normal | Accepted | 2026-11-22 | Environment-neutral scenarios: the configuration chooses where and how | [ADR-0003 on the site](https://raitonbl.github.io/sauron/specification/decisions/#adr-0003) |
| ADR-0002 | CRITICAL | Accepted | 2026-11-22 | A separate plugin SDK, versioned on its own | [ADR-0002 on the site](https://raitonbl.github.io/sauron/specification/decisions/#adr-0002) |
| ADR-0026 | normal | Accepted | 2026-11-18 | Gherkin as the scenario language | [ADR-0026 on the site](https://raitonbl.github.io/sauron/specification/decisions/#adr-0026) |
| ADR-0022 | CRITICAL | Accepted | 2026-11-18 | A verifiable supply chain; tested on Linux, macOS binaries built and not tested (decision 24) | [ADR-0022 on the site](https://raitonbl.github.io/sauron/specification/decisions/#adr-0022) |
| ADR-0001 | normal | Accepted | 2026-11-18 | A built-in vocabulary, extended only by plugins | [ADR-0001 on the site](https://raitonbl.github.io/sauron/specification/decisions/#adr-0001) |
