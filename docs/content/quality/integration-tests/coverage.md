+++
title = "Coverage"
description = "Which requirements the integration test cases verify, what each verified one leaves unobserved, and what no case reaches yet."
weight = 2

[extra]
kind = "narrative"
audience = ["product-owner", "operator", "developer"]
level = "reference"
listing = "coverage"
+++

A requirement is `verified` when the Then lines of one or more cases of the [Test plan](@/quality/integration-tests/test-plan.md) observe the behaviour its statement requires. Every other requirement is `implemented`: Sauron does it, and no integration test case checks it yet. A case that only passes through a behaviour on its way, such as a parameter filled so that a download works, does not verify it, and unit tests do not count.

## What no case reaches

- No case runs `sauron vocabulary`.
- No case reaches a Git Repository Server or a CI Workflow Engine, so no scenario that changes a repository or follows a workflow passes.
- No case starts a plugin.
- No case sends a signal to a run.
- No case uses a registry, an image, a container or a program.
- Of the problems `sauron validate` reports, the cases cover only a feature file that does not parse.
- {{ <ref id="ITC-005" /> }} checks a refusal that no requirement states.

Of each verified requirement, no case observes:

- {{ <ref id="REQ-F-001" /> }}: the numbering of two folders that would have the same path.
- {{ <ref id="REQ-F-003" /> }}: the totals and the list of scenarios.
- {{ <ref id="REQ-F-008" /> }}: its report, and a path that does not end in `.feature`.
- {{ <ref id="REQ-F-009" /> }}: a subdirectory being ignored, and a book with no feature file.
- {{ <ref id="REQ-F-010" /> }}: a book where one feature file fails and another passes.
- {{ <ref id="REQ-F-011" /> }}: the order of the parts, and which output carries them.
- {{ <ref id="REQ-F-046" /> }}: nothing; each part of its statement is observed.
- {{ <ref id="REQ-F-057" /> }}: a book that mixes valid and invalid feature files.
- {{ <ref id="NFR-SEC-002" /> }}: tokens, passwords and plugin settings.
- {{ <ref id="NFR-SUP-003" /> }}: the values of the name, the version and the commit.
