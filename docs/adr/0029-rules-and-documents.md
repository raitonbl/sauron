# ADR-0029: Rules live in pillar constitutions enforced by the linters already run, the architecture in one lean overview, and the agents' instructions in one file

Status: Accepted · Date: 2026-11-29 · Importance: normal

## Decision

- **Rules are enforced by the linters the repository already runs, or by review; no checker package enters a module.** The exports check and the goroutine check are dropped (2026-11-29); the rules stay in the CONSTITUTION files. Confirmed 2026-11-29: golangci-lint's `forbidigo` linter, in `cli/.golangci.yml`, enforces four CLI rules: no `config.NewSecretMask` outside `app.Execute`, no `http.DefaultClient`, `http.DefaultTransport` or `http.Get`/`Post`/`Head`/`PostForm` outside the graph's client, no global OpenTelemetry tracer, and no `pond.NewPool` outside `newAppPondPool`. "At most two results" stays a review rule. The `semaphore` depguard rule, which no import used, is deleted.
- **The root constitution has ten pillars,** each with Mandatory, Recommended, Exceptions and Verification. A module's file lists only the pillars it adds to, under the same headings, and a module rule that overrides a root rule is listed under Exceptions, naming it. Whether a rule is Mandatory or Recommended was decided rule by rule by the maintainer. The root bullet that forbade `cli/pkg` is rewritten to the rule that holds.
- **One file per fact or rule.** Facts and inventories leave the rule files for the architecture text; the root README holds the one module map; each rule is stated once; a rule names its enforcer (a depguard or forbidigo rule, a test, a Make target or a Makefile variable), never a README section. The mock inventories are dropped.
- **A lean root `ARCHITECTURE.md`** describes the system, the modules, their dependency direction, the flows and the lifecycle, and links the module READMEs for the detail. Per-module architecture files, with the cut of the symbol-level detail, are a later, separate step.
- **`AGENTS.md` is the one agents' file:** modes (assess, plan, implement), the alignment steps for a substantial change, a validation gate by Make target, a "never" list, and a pointer to `DECISIONS.md`. The standing conventions and the practised but unwritten rules are promoted into the pillars, each with its verification. The agents' working files stay untracked.
- **Commits follow Conventional Commits,** with a scope and a body that says why; no check enforces it.
- **Tests mock with testify only, with no exception.** The GitHub, Argo and GitLab fake servers, GitLab's generated gomock mocks and the transport tests' `httptest` servers are rewritten as testify mocks of `http.RoundTripper` or of client-go's interfaces; `go.uber.org/mock` leaves `cli/go.mod`.
- **The site matches the binary.** The commands page is rewritten from the code, the server the root command starts is described, every page quoting a removed command or flag is fixed, and requirement and ADR text is amended with its IDs kept.

## Reason

- golangci-lint's `unused` does not report exported names, golangci-lint 2.14 has no linter for a bare `go` statement, and the maintainer wants no package in the code for checks. Four rules that review alone enforced could be checked by a linter already in use.
- A depguard rule still described the semaphore the pool tree replaced, and nothing imported it. The root rule against `cli/pkg` was false, and the CLI's file overrode it silently.
- Ten pillars fit the root, not every module; the Performance pillar had no rule, and no commit or review rule existed. 37 of 51 commit subjects were `chore: update`.
- The CLI's constitution held facts and inventories while its README restated rules; the module table existed three times with different summaries; the testify and exports rules were stated in several constitutions. A rule that needs a README section to be complete makes the two files depend on each other.
- An `ARCHITECTURE.md` was requested while three written rules gave the architecture to the READMEs, and `cli/README.md` was 122 KB, 118 KB of it symbol-level architecture.
- `AGENTS.md` had no modes, no alignment steps, no "never" list, no validation gate and no pointer to the decisions, so every workflow brief restated them. Practices the CI enforces and the maintainer's standing conventions were stated in no rule file.
- The fake servers were the one exception to the root testify rule; rewriting them leaves the rule with none.
- The only specification documented a removed command and flag, had no root server, and its signals paragraph was false while the server ran.

## Consequences

- Rule: [CONSTITUTION.md](../../CONSTITUTION.md), all ten pillars, and the module constitutions ([cli](../../cli/CONSTITUTION.md), [plugin-sdk](../../plugin-sdk/CONSTITUTION.md), [integration-test](../../integration-test/CONSTITUTION.md), [webapp](../../webapp/CONSTITUTION.md)); `cli/.golangci.yml` (forbidigo).
- Fact: [ARCHITECTURE.md](../../ARCHITECTURE.md); [README.md, Modules](../../README.md#modules).
- Site: [Commands reference](https://raitonbl.github.io/sauron/use/commands/#commands-and-flags), [Exit status](https://raitonbl.github.io/sauron/use/commands/#exit-status) and [Signals](https://raitonbl.github.io/sauron/use/commands/#signals).
- The decision records' own rules are [ADR-0037](0037-decision-records.md).
