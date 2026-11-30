# ADR-0034: One vocabulary: an execution is the scheduler's, a run is the runner's

Status: Accepted · Date: 2026-11-29 · Importance: normal

## Decision

- **The runner's words.** The runner's input is a run plan, and the changes it tells are a run's. The report directory has one spelling, on the plan and on the run request. The scheduler keeps "execution" for what it holds.
- **Parsed and announced models.** The parsed feature file (contents, pickles, lookup maps) is called a feature file, and the header the bus announces is a feature. A pickle with its source is a pickle, and the planned scenario is a scenario.
- **No "port".** The design, the code and the site never call a type a port; the published layering record, ADR-0008, is rewritten in place without it.
- The renames were one mechanical pass, after the structural changes.

## Reason

- The runner's input and output carried the scheduler's word, and the use-case package aliased the result back to a run. One field was abbreviated in one place and spelled out in another. The runner package's rename from "execution" to "runner" was the new evidence that reopened the names.
- The published layering record used "port", the word already removed from the code.
- The feature and scenario renames, and the rule against "port" itself: not written down when it was decided.

## Consequences

- In the service layer, "execution" names only what the scheduler holds and "run" what the runner does, and no type is called a port; review checks the names.
- Published: [ADR-0008](https://raitonbl.github.io/sauron/architecture/containers/sauron-cli/design-decisions/#adr-0008) and [Running a collection](https://raitonbl.github.io/sauron/architecture/containers/sauron-cli/running-a-collection/).
