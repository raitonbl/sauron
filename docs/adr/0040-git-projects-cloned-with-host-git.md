# ADR-0040: Projects from Git repositories are cloned and fetched with the host's git

Status: Proposed · Date: 2026-12-02 · Importance: CRITICAL

## Context

- A project lives today only as a folder on the user's machine. Teams keep their feature files in Git repositories, so a user copies or clones them by hand before Sauron can run them.
- Reaching a private repository needs credentials. The machine already holds them, in git's credential helpers and in its SSH configuration, and the user expects Sauron to work wherever git already works.
- A run must be repeatable and must match what was checked: the commit that is validated, the scenarios offered for selection and the commit that runs have to be the same one.
- Executions run side by side, and the command line and the web app may use the same machine, and the same clone, at once.
- The web app listens on loopback only, but any account on the machine can call it.

## Decision

- **The host's git does the work.** Sauron clones and fetches by running the git installed on the machine, so the machine's own credential helpers and SSH configuration apply. Sauron stores, asks for and manages no credential.
- **Adding a project takes a URI, a ref and a sub-path.** The ref is a branch, a tag or a commit, `main` by default. The sub-path is picked from the fetched tree. The name, description and tags are then prefilled from the project's index and may be changed.
- **The name is unique and fixed once added.** A name already taken is refused. Afterwards only the ref can be changed, on the project's settings, and the project's executions are kept; the URI and the sub-path cannot. No execution overrides the ref.
- **The clone is the project's folder in Sauron's home** (see ADR-0038). A marker file inside its `.git` folder holds the source (URI, ref, sub-path) and the description and tag overrides, and marks the clone as Sauron's.
- **A folder with `.git` but no marker is a local project.** Sauron never fetches or resets it.
- **Opening a new execution fetches the ref** and hard-resets the clone's working tree to it. Validation, the scope offered for selection and the run all use that pinned commit. The execution records the commit together with its parameter values. Fetching again refreshes the commit and validates again.
- **Each execution runs in its own git worktree** at its pinned commit, in the execution's folder (see ADR-0038), removed with the execution (see ADR-0031). A later fetch never changes the files of a running execution.
- **The command line runs Git projects too.** `sauron run` takes `--type local|git`, local by default, with `--ref` and `--path` for the sub-path. When a project with that URI and sub-path is already added in home, it fetches that clone and runs in a worktree of its own, recording no execution in home (see ADR-0031). Otherwise it clones into a temporary folder, removed after the run. The command line never adds a project.
- **A lock on the clone guards the fetch and the worktree's creation,** because the command line and the server may touch the same clone at once.
- **Any URI git accepts is passed as given,** with no scheme allowlist. This is an accepted risk, recorded in the threat model.

[Web app](https://raitonbl.github.io/sauron/concepts/web-app/) and [Commands](https://raitonbl.github.io/sauron/reference/commands/) state the outcome.

## Alternatives considered

**A Git library inside Sauron:** it does not use the host's credential helpers and SSH configuration the way git does, so a repository git reaches could fail in Sauron.

**Fetching when Start is pressed:** the run could use a commit other than the one validated and offered for selection.

**A per-execution ref override:** each execution would need its own fetch, validation and checkout for what the project's ref already gives.

**One shared checkout per project:** a fetch would change files under a running execution, or would have to be refused while one runs.

**An exported copy of the tree per execution:** it copies the whole tree every time, where a worktree shares the clone's objects.

**Treating any folder with `.git` as a Git project:** Sauron would fetch and reset a clone the user made, dropping their edits.

**Allowing only https and ssh URIs:** the user chose to accept any URI git takes, and to record the risk.

**The command line always cloning to a temporary folder:** slower on large repositories already cloned in home.

## Consequences

- A Git project's past execution names the exact commit it ran, and a running execution's files never change under it, which its own worktree enforces.
- Sauron reaches exactly the repositories the machine's git reaches. A machine without git, or without access, cannot add or run a Git project, and the error comes from git.
- A clone the user made in home stays the user's: without the marker it is a local project, never fetched or reset.
- Any account on the machine that can call the web app can make Sauron run git against any URI git accepts. The threat model lists it as an accepted gap.
- The command line and the server may share a clone; the lock serialises their fetches and worktree creation, and each run keeps its own worktree.
- Published: [Web app](https://raitonbl.github.io/sauron/concepts/web-app/), [Commands](https://raitonbl.github.io/sauron/reference/commands/), [Threats](https://raitonbl.github.io/sauron/specification/security/threats/), [Known gaps](https://raitonbl.github.io/sauron/specification/security/known-gaps/).
- Related: ADR-0011, ADR-0031, ADR-0038.
