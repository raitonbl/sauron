+++
title = "Reporting a vulnerability"
description = "A vulnerability in Sauron is reported privately, through GitHub's private vulnerability reporting on the repository, and never in a public issue."
weight = 4

[extra]
kind = "narrative"
audience = ["security", "operator", "developer", "plugin-author"]
level = "reference"
+++

Report a vulnerability in Sauron through GitHub's private vulnerability reporting on the repository, and not in a public issue.

## How to report

Open the repository's Security tab and choose "Report a vulnerability", or go straight to the [report form](https://github.com/Delfimarime/sauron/security/advisories/new).

## What to include

- What `sauron version` prints: the name, the version and the commit, described under [Commands and flags](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#commands-and-flags).
- The command and the configuration that show the problem, with every secret removed.
- What happened, and what should have happened.

## Privacy

Only you and the repository's maintainers see the report until an advisory is published.
