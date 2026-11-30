# ADR-0034: One vocabulary: an execution is the scheduler's, a run is the runner's

Status: Accepted · Date: 2026-11-29 · Importance: normal

## Decision

- **The runner's words.** `service.ExecutionPlan` is `service.RunPlan` (`run_plan.go`); `RunChange.Execution` is `RunChange.Run`; the report directory has one spelling, `ReportDirectory`, on the plan and on `usecase.RunRequest`. The scheduler keeps "execution" for what it holds.
- **Parsed and announced models.** The parsed feature file (contents, pickles, lookup maps) is `service.FeatureFile`, and the header the bus announces is `service.Feature`. A pickle with its source is `service.Pickle`, and the planned scenario is `service.Scenario`.
- **No "port".** The design, the code and the site never call a type a port; the published layering record, ADR-0008, is rewritten in place without it.
- The renames were one mechanical pass, after the structural changes.

## Reason

- The runner's input and output carried the scheduler's word, `usecase` aliased the result back to a run, and one field was spelled `ReportDir` in one place and `ReportDirectory` in another. The package's rename from `service/execution` to `service/runner` was the new evidence that reopened the names.
- The published layering record used "port", the word already removed from the code.
- The feature and scenario renames, and the rule against "port" itself: not written down when it was decided.

## Consequences

- Rule: [cli/CONSTITUTION.md](../../cli/CONSTITUTION.md), pillar IV (naming).
- Fact: [cli/README.md, Service layer](../../cli/README.md#service-layer-internalservice).
- Site: [ADR-0008](https://raitonbl.github.io/sauron/architecture/containers/sauron-cli/design-decisions/#adr-0008) and [Running a collection](https://raitonbl.github.io/sauron/architecture/containers/sauron-cli/running-a-collection/).
