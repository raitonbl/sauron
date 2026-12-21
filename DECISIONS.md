# Decisions

One line per decision, ascending by number; the record holds the detail, its status and its date. Where a record lives and how it is written is a rule of the documentation module, [docs/CONSTITUTION.md, "ADR or not"](docs/CONSTITUTION.md#adr-or-not); importance `CRITICAL` marks a decision that binds every change in its area (a boundary, the security chain, the supply chain), and any other is `normal`.

## System

| ID | Decision | Importance |
|---|---|---|
| ADR-0001 | [Gherkin as the scenario language](https://raitonbl.github.io/sauron/specification/decisions/#adr-0001) | normal |
| ADR-0002 | [Environment-neutral scenarios: the configuration chooses where and how](https://raitonbl.github.io/sauron/specification/decisions/#adr-0002) | normal |
| ADR-0003 | [A versioned, strict configuration](https://raitonbl.github.io/sauron/specification/decisions/#adr-0003) | normal |
| ADR-0004 | [A built-in vocabulary, extended only by plugins](https://raitonbl.github.io/sauron/specification/decisions/#adr-0004) | normal |
| ADR-0005 | [A gRPC-based plugin system](https://raitonbl.github.io/sauron/specification/decisions/#adr-0005) | CRITICAL |
| ADR-0006 | [A separate plugin SDK, versioned on its own](https://raitonbl.github.io/sauron/specification/decisions/#adr-0006) | CRITICAL |
| ADR-0007 | [Plugins declare their sentences and settings before they are configured](https://raitonbl.github.io/sauron/specification/decisions/#adr-0007) | normal |
| ADR-0008 | [Plugins are isolated from Sauron's secrets](https://raitonbl.github.io/sauron/specification/decisions/#adr-0008) | CRITICAL |
| ADR-0009 | [Versioned documents from the binary: the vocabulary, the commands and the configuration keys](https://raitonbl.github.io/sauron/specification/decisions/#adr-0009) | normal |
| ADR-0010 | [Every run writes a versioned report directory](https://raitonbl.github.io/sauron/specification/decisions/#adr-0010) | normal |
| ADR-0011 | [Every project lives in Sauron's home, one folder per project](https://raitonbl.github.io/sauron/specification/decisions/#adr-0011) | normal |
| ADR-0012 | [Projects from Git repositories are cloned and fetched with the host's git](https://raitonbl.github.io/sauron/specification/decisions/#adr-0012) | CRITICAL |
| ADR-0013 | [An execution keeps only its outcome, derived once from its events, and each project keeps a bounded history in Sauron's home](https://raitonbl.github.io/sauron/specification/decisions/#adr-0013) | normal |
| ADR-0014 | [A custom type applies where it is defined: the configuration everywhere, a project's to its parameters](https://raitonbl.github.io/sauron/specification/decisions/#adr-0014) | normal |
| ADR-0015 | [The web API's contract is one hand-written OpenAPI document that the tests hold the samples to](https://raitonbl.github.io/sauron/specification/decisions/#adr-0015) | normal |
| ADR-0016 | [A verifiable supply chain](https://raitonbl.github.io/sauron/specification/decisions/#adr-0016) | CRITICAL |
| ADR-0031 | [A Git project's shared values live with Sauron's mark, over its repository's file; a local project's in its values file](https://raitonbl.github.io/sauron/specification/decisions/#adr-0031) | normal |
| ADR-0032 | [AI agents reach Sauron's operations as tools, on its local listener or through a command of their own](https://raitonbl.github.io/sauron/specification/decisions/#adr-0032) | CRITICAL |
| ADR-0033 | [A project's feature files are read up to one sub-folder deep, each named by its path](https://raitonbl.github.io/sauron/specification/decisions/#adr-0033) | normal |
| ADR-0034 | [A scenario may name the preset of parameter values it runs with](https://raitonbl.github.io/sauron/specification/decisions/#adr-0034) | normal |
| ADR-0035 | [A scenario may put plain project variables in place for its run](https://raitonbl.github.io/sauron/specification/decisions/#adr-0035) | normal |
| ADR-0039 | [The CLI drives a running Sauron through its web API, and runs in process only where none is running](https://raitonbl.github.io/sauron/specification/decisions/#adr-0039) | CRITICAL |

## Sauron CLI

| ID | Decision | Importance |
|---|---|---|
| ADR-0017 | [The CLI is modules that meet through services, each layered; the commands compose](https://raitonbl.github.io/sauron/specification/decisions/sauron-cli/#adr-0017) | CRITICAL |
| ADR-0018 | [Built-in capabilities](https://raitonbl.github.io/sauron/specification/decisions/sauron-cli/#adr-0018) | normal |
| ADR-0019 | [The host's registry configuration reused; no package clients run](https://raitonbl.github.io/sauron/specification/decisions/sauron-cli/#adr-0019) | normal |
| ADR-0020 | [Scenario files on disk, one folder per scenario](https://raitonbl.github.io/sauron/specification/decisions/sauron-cli/#adr-0020) | normal |
| ADR-0021 | [Parallel execution with ordered groups](https://raitonbl.github.io/sauron/specification/decisions/sauron-cli/#adr-0021) | normal |
| ADR-0022 | [Scenarios bounded per process and per run; executions unbounded](https://raitonbl.github.io/sauron/specification/decisions/sauron-cli/#adr-0022) | normal |
| ADR-0023 | [Graceful interruption: cancel, then kill](https://raitonbl.github.io/sauron/specification/decisions/sauron-cli/#adr-0023) | normal |
| ADR-0024 | [Secrets masked at every output](https://raitonbl.github.io/sauron/specification/decisions/sauron-cli/#adr-0024) | CRITICAL |
| ADR-0025 | [Event-driven run reporting](https://raitonbl.github.io/sauron/specification/decisions/sauron-cli/#adr-0025) | normal |
| ADR-0026 | [A per-scenario report with its own traces and logs](https://raitonbl.github.io/sauron/specification/decisions/sauron-cli/#adr-0026) | normal |
| ADR-0027 | [Engine facts recorded as soon as known](https://raitonbl.github.io/sauron/specification/decisions/sauron-cli/#adr-0027) | normal |
| ADR-0028 | [Telemetry stays local: no network export](https://raitonbl.github.io/sauron/specification/decisions/sauron-cli/#adr-0028) | normal |
| ADR-0037 | [A scenario that a drain or a cancel keeps from starting ends cancelled, with the cause](https://raitonbl.github.io/sauron/specification/decisions/sauron-cli/#adr-0037) | normal |

## Unpublished

| ID | Decision | Importance |
|---|---|---|
| ADR-0029 | [The scheduler runs many executions, the runner one plan, and they stay apart behind one run call](docs/adr/0029-scheduler-and-runner-kept-apart.md) | CRITICAL |
| ADR-0030 | [Every command exits 0, 1, 2, 3, 64, 69 or 130, and a run's status is its execution's outcome](docs/adr/0030-exit-statuses.md) | normal |
