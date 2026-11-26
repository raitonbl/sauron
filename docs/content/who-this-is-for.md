+++
title = "Who this is for"
description = "What each of the seven audiences of this site finds here, and the pages each one starts with."
weight = 3

[extra]
kind = "narrative"
audience = ["non-technical", "product-manager", "product-owner", "operator", "developer", "plugin-author", "security"]
level = "reference"
+++

Each page of the sidebar names the audiences it is written for, under its title. The table gives, for each audience, what its pages hold and the ones to start with. The operator audience includes whoever writes scenarios.

| Audience | What you find | Start with |
|---|---|---|
| Non-technical | The problem Sauron addresses, what it does, and its concepts, without package or type names. | [Story](@/story.md), [Mental model](@/mental-model.md) |
| Product manager | The same overview, the capabilities Sauron offers its users, and the people and systems around it. | [Story](@/story.md), {{ <ref id="FEAT-01" /> }}, [System context](@/architecture/context.md) |
| Product owner | The requirements, each with its acceptance criteria and the features that deliver it; a verified requirement also lists the integration test cases that check it, and [Coverage](@/quality/integration-tests/coverage.md) says which requirements are verified. | {{ <ref id="FEAT-01" /> }}, {{ <ref id="REQ-F-001" /> }}, {{ <ref id="NFR-SEC-001" /> }} |
| Operator | How a run behaves, from the command to the report, and the sentences a scenario can use. | {{ <ref id="FEAT-01" /> }}, [The vocabulary](@/use/vocabulary.md), [Mental model](@/mental-model.md) |
| Developer | The systems Sauron works with, the requirements and, on [Coverage](@/quality/integration-tests/coverage.md), the ones integration test cases verify, and the components a control sits in. | [System context](@/architecture/context.md), {{ <ref id="REQ-F-001" /> }}, {{ <ref id="CTL-001" /> }} |
| Plugin author | Where the plugin author stands among the people and systems around Sauron, and how a plugin lets Sauron check an external system. | [System context](@/architecture/context.md), [Sauron plugin](@/architecture/containers/sauron-plugin.md), [Mental model](@/mental-model.md) |
| Security | The threats, the controls that mitigate them, and the security requirements. | {{ <ref id="THR-001" /> }}, {{ <ref id="CTL-001" /> }}, {{ <ref id="NFR-SEC-001" /> }} |
