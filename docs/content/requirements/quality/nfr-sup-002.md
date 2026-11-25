+++
title = "No test framework in a binary"
description = "Neither the CLI nor a plugin binary shall link a test framework: testify never, and godog never in a plugin."
weight = 702

[extra]
kind = "requirement"
audience = ["security", "developer"]
level = "detail"
id = "NFR-SUP-002"
area = "supply-chain"
priority = "unset"
status = "implemented"
+++

What ships is only what runs: test code and its libraries stay out of the binaries you install. A lint rule enforces it in both modules.

## Acceptance

- Given an import of testify outside a test file or a mock package, when the code is linted, then the lint fails.

## Verification

No named test proves this behaviour, so its status is implemented: the CLI behaves as its source states.

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the root CONSTITUTION under [Where code lives](https://github.com/Delfimarime/sauron/blob/main/CONSTITUTION.md#where-code-lives).
{% </deep> %}
