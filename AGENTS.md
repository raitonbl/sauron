# AGENTS.md

Sauron: a Go multi-module repository with a web app that runs Gherkin scenarios against CI engines. `CLAUDE.md` links to this file, which only says where to look: the engineering facts live in the README files, how the modules and the CLI's layers fit in [ARCHITECTURE.md](ARCHITECTURE.md), the rules in the CONSTITUTION files, why each choice was made in [DECISIONS.md](DECISIONS.md), and the user-facing facts in the documentation site.

## Project map

- `cli/`: [cli/README.md](cli/README.md), [cli/CONSTITUTION.md](cli/CONSTITUTION.md)
- `plugin-sdk/`: [plugin-sdk/README.md](plugin-sdk/README.md), [plugin-sdk/CONSTITUTION.md](plugin-sdk/CONSTITUTION.md)
- `integration-test/`: [integration-test/README.md](integration-test/README.md), [integration-test/CONSTITUTION.md](integration-test/CONSTITUTION.md)
- `webapp/`: [webapp/README.md](webapp/README.md), [webapp/CONSTITUTION.md](webapp/CONSTITUTION.md)
- `docs/`: [docs/README.md](docs/README.md), [docs/CONSTITUTION.md](docs/CONSTITUTION.md)

[README.md](README.md) covers the whole repository: what each module is, how the modules relate, layout, commands and CI routing.

<important if="you need to build, test, lint, generate or run anything">
The commands are in the root `Makefile` (`make <module>/<target>`), listed in the Commands section of [README.md](README.md) and in each module's README. The checks a change must pass are under [Validation](#validation).
</important>

<important if="you are writing, changing or reviewing code or tests">
Read [CONSTITUTION.md](CONSTITUTION.md) and the CONSTITUTION of the module you change. A module's rules add to the root's and win inside that module.
</important>

<important if="you need to know where a change goes, how a package works or where something lives">
Read [ARCHITECTURE.md](ARCHITECTURE.md) for how the modules and the CLI's layers fit, then the Architecture section of the module's README.
</important>

<important if="you are about to propose a change to a boundary, a contract or a rule">
Read [DECISIONS.md](DECISIONS.md) first. Never re-propose an option a record rejected without new evidence. Cite the file and symbol a proposal relies on, and ask when the repository does not say.
</important>

<important if="a change alters a command, a flag, a configuration key, a sentence rule, a report file, telemetry or the plugin contract">
Update the page under `docs/content/` that holds it: [docs/README.md](docs/README.md) says which.
</important>

<important if="a change alters a documented fact or rule">
Update the one file that holds it. Never copy it into another file, this one included.
</important>

## Modes

- **assess**: read-only. No file edit and no command that changes state. Every finding cites `path:line`.
- **plan**: writes only under `.agents/artifacts/<task>/`, which is git-ignored.
- **implement**: only after the user approved the plan, and only the approved scope.

## Substantial changes

A change is substantial when it touches a package boundary or an import rule; a contract (a service, the REST or SSE API, the plugin protocol, the report files); the graph composition; the pool tree or anything concurrent; the web server's security chain; a CI gate; or a CONSTITUTION rule. For one:

1. Inspect the existing implementation.
2. Identify the problem and the evidence for it.
3. Explain the proposed approach and its alternatives.
4. Evaluate the risks and the compatibility implications.
5. Ask the user for alignment before changing code.
6. Implement only after approval.
7. Validate the implementation against the agreed requirements.

## Validation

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
- Track `.agents/`.

## For Claude only

<important if="you are writing or reviewing Go code">
The user's skills and agents under `~/.claude/` apply. This is a personal project, so the `golang-personal-*` skills apply, together with the unqualified base skills. A project-level `.claude/` would override them. The CONSTITUTION files win over any skill.
</important>

<important if="you need the product specification">
The specification is the documentation site under `docs/content/`: [docs/README.md](docs/README.md) says where each kind of page lives, and [docs/CONSTITUTION.md](docs/CONSTITUTION.md) how a page is written. It is the only specification.
</important>
