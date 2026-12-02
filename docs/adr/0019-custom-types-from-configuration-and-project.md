# ADR-0019: Custom types come from the configuration and from a project, never from a plugin

Status: Proposed · Date: 2026-12-02 · Importance: normal

## Context

- A plugin's sentence may take a value narrower than a built-in type allows: an environment that is one of `dev`, `staging` and `prod`, or a number of replicas from 1 to 5.
- A plugin runs in a process of its own (ADR-0004) and cannot see Sauron's configuration. Sauron, the host, resolves the types when the plugins declare their sentences, so that `validate` works without credentials.
- Until now custom types came only from the configuration, under `types`. Every project then shared one set of types, though a project's scenarios often need values of their own: the environments one team deploys to are not another's.
- A project now has an index that holds its name, its parameters and its own `types` (see ADR-0038). Some views, the vocabulary page and the `sauron show vocabulary` command, list sentences with no project at hand.

## Decision

- **Two sources of custom types.** A type comes from the configuration, under `types`, or from a project's index, under `types`. Both use the same keywords: a subset of JSON Schema for one simple type, as before.
- **Within a project, the project's type wins.** A project type of the same name as a configuration type replaces it for that project's validations and runs, and for no other project.
- **A plugin never defines a type.** It names one in a sentence, as `{<name>}`, and Sauron resolves the name.
- **Built-in names stay reserved.** Neither the configuration nor a project may define a type named after a built-in placeholder.
- **A view with no project lists an unknown type, it does not fail.** A plugin's sentence that names a type no configuration defines is listed by the vocabulary page and `sauron show vocabulary` as "type defined per project".
- **Only a project that lacks the type fails.** Validating or running a project whose index and configuration both lack a type a plugin's sentence names fails, naming the sentence and the type.

[Configuration](https://raitonbl.github.io/sauron/reference/configuration/#configuration), [Plugin SDK](https://raitonbl.github.io/sauron/reference/plugin-sdk/#custom-placeholders) and Projects state the outcome.

## Alternatives considered

**Types only in the project index:** it removes the global types that every project shares, so a type all projects use would be copied into each index.

**A clash between a project type and a configuration type is an error:** it forbids a project from narrowing a shared type, such as allowing only the environments that project deploys to.

**Every type a plugin sentence names must be in the configuration:** projects could only override a type, never add one, and the global views would fail as soon as one project adds a type of its own.

## Consequences

- A value is still checked against its type once its dynamic values are filled, before the plugin is called; the type is the project's when the project defines it, else the configuration's. `sauron validate` reports a refused literal value beforehand.
- A plugin's sentence that names an unknown type no longer fails every command that launches the plugins: the vocabulary views list it as "type defined per project", and only the validation or run of a project that lacks it fails.
- A project's types are checked when its index is read, with the keyword rules the configuration's types follow: a `pattern` must compile, bounds must leave a value, and each `enum` and `examples` value must be one the type takes. A built-in name is refused in both sources.
- The vocabulary lists the configuration's custom types beside the built-in ones, tagged "from the configuration".
- Sauron's own sentences use built-in placeholders only.
- Published: [Configuration](https://raitonbl.github.io/sauron/reference/configuration/#configuration), [Plugin SDK](https://raitonbl.github.io/sauron/reference/plugin-sdk/#custom-placeholders), [Commands](https://raitonbl.github.io/sauron/reference/commands/), [Web app](https://raitonbl.github.io/sauron/concepts/web-app/), Projects (not yet written).
- Related: ADR-0001, ADR-0004, ADR-0021, ADR-0038.
