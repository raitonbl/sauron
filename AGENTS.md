# AGENTS.md

The entry point for agents; `CLAUDE.md` is a link to it. It holds two things and no project fact: where each kind of fact lives, and how an agent works in this repository. What Sauron is: [README.md](README.md).

## Where to look

| You need | Read |
|---|---|
| What Sauron is, the modules (each with its README and CONSTITUTION), the commands, CI | [README.md](README.md) |
| How the modules and the CLI's parts fit; where a change goes | [ARCHITECTURE.md](ARCHITECTURE.md), then the Architecture section of the module's README |
| The rules | [CONSTITUTION.md](CONSTITUTION.md) and the CONSTITUTION of the module you change |
| Why a choice was made | [DECISIONS.md](DECISIONS.md) |
| What the product does: the only specification | the site under `docs/content/`; [docs/README.md](docs/README.md) says which page holds which fact |

<important if="you are writing, changing or reviewing code or tests">
Read CONSTITUTION.md and the module's CONSTITUTION before the first edit.
</important>

<important if="you are about to propose a change to a boundary, a contract or a rule">
Read DECISIONS.md first. Never re-propose an option a record rejected without new evidence. Cite the file and symbol a proposal relies on; ask when the repository does not say.
</important>

<important if="a change alters what a user sees: a command, a flag, a configuration key, a sentence, a report file, telemetry, the web API or the plugin contract">
Update its page under `docs/content/` in the same change.
</important>

<important if="a change alters a documented fact or rule">
Update the one file that holds it and link it from elsewhere (CONSTITUTION.md, pillar X). Add no fact to this file.
</important>

## Modes

- **assess**: read-only. No file edit and no command that changes state. Every finding cites `path:line`.
- **plan**: writes only in the agents' working folder, which is git-ignored.
- **implement**: only after the user approved the plan, and only the approved scope.

## Changes that need the user's agreement first

A change needs it when it calls for a decision record ([docs/CONSTITUTION.md, "ADR or not"](docs/CONSTITUTION.md#adr-or-not)), or changes a CONSTITUTION rule, anything concurrent, the web server's security chain or a CI gate. Before any code:

1. Show the current implementation and the evidence of the problem.
2. Propose the approach and its alternatives.
3. State the risks and what it breaks.
4. Ask, and wait.

Then implement the approved scope and validate it against what was agreed.

## Done

Run, from the repo root, the targets for what the change touches:

| Change | Targets |
|---|---|
| `cli/` | `make cli/lint cli/test` |
| behaviour a user sees | also `make cli/compile integration-test/test` |
| `plugin-sdk/` | `make plugin-sdk/lint plugin-sdk/test`, and `make plugin-sdk/proto` after a contract change |
| `webapp/` | `make webapp/lint webapp/test webapp/build` |
| `docs/`, or any file that links the site | `make docs/check` |

Done means these pass on the tree as it is.

## Never

- Put a secret, a token or a credential in output.
- Use `--no-verify`, a force push or any other bypass of a hook.
- Disable, loosen or exclude a linter rule, a test or a security control to make a check pass, without the user's approval.
- Record a proposal as Accepted.
- Pin a commit id in a check: the user commits while agents work.
- Commit, stage or push unless the user asks.
- Track the agents' working folder.

## For Claude only

This is a personal project: the user's `personal` skills apply with the base skills, and the CONSTITUTION files win over any skill.
