# ADR-0037: One index over two homes of decision records, rewritten in place until the first release

Status: Accepted · Date: 2026-11-29 · Importance: normal

## Decision

- **One index, two homes, one sequence.** The root decisions index lists every record. Product and system records stay on the site's two decision pages. Engineering records (a convention inside packages, a framework choice, a record still Proposed) live unpublished, one file per record beside the site's sources, and the site's page rules do not apply to them. They state behaviour: they may name the frameworks and libraries Sauron is built with, never its code (a package, type, function, field, file, test, Make target or CI job), and they link only the site. A number is taken once, in the index, for either home; the first number after the site's was 0027.
- **Rewritten in place before the first release.** An outdated record is rewritten, or replaced under its number; no record is marked superseded and none points to a successor. ADR-0010 is rewritten in place to the pool tree.
- **IDs are frozen from the first release.** Before it, a removed acceptance criterion's later siblings are renumbered in place, with every reference (REQ-F-009.3 and .4 became .2 and .3). From it, an ID is never reused or renumbered.
- **Decided items are recorded without alternatives:** a record of a decision taken before it was written has Decision, Reason and Consequences. A Reason states only what a written source says; where none does, it says so.
- **The decisions of 2026-11-28 and 2026-11-29 are recorded as twelve grouped records:** ADR-0027 to ADR-0037, unpublished, and the site's ADR-0022, which already states the twelfth group. No record repeats a site record.

## Reason

- The reasons and rejected alternatives of the decisions of 2026-11-28 and 2026-11-29 were in untracked files, and 37 of 51 commit subjects were `chore: update`. The site already held 24 records and cannot host a framework-level or a Proposed record: its pages name no library, state no planned work and hold no draft.
- A second, fresh scheme would have given two decision logs, two "ADR-0008"s and two templates.
- No release has been made yet. ADR-0010 still described the semaphore the pool tree replaced.
- For several decided items the alternatives were never written down, and the site's rules forbid supplying them by inference.
- The grouping into twelve records: not written down when it was decided.
- Records that named packages, types, files and tests went stale with each rename, and they repeated rules and facts their own files hold. On 2026-11-30 the maintainer asked that records describe behaviour and name only frameworks and libraries.

## Consequences

- The index is the one way into the records. A record links only the site, names another record by its ID, and names no code.
- Published: [ADR-0010](https://raitonbl.github.io/sauron/architecture/containers/sauron-cli/design-decisions/#adr-0010) and the [system decisions](https://raitonbl.github.io/sauron/architecture/decisions/) page.
