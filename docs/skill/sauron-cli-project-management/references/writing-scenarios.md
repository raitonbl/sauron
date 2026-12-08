# Writing scenarios

A scenario is Gherkin, and every step is one sentence of the user's vocabulary. Why the vocabulary is closed, and the groups of sentences: https://raitonbl.github.io/sauron/concepts/the-language/.

## Steps

1. Read the vocabulary. MCP: `get_vocabulary`. CLI: `sauron show vocabulary --format yaml` (https://raitonbl.github.io/sauron/reference/commands/#the-vocabulary). The document's shape: https://raitonbl.github.io/sauron/reference/vocabulary-document/.
2. For each thing the user wants checked, find the sentence whose description says it. Copy its text exactly.
3. Fill each placeholder with a value of its type. The types: https://raitonbl.github.io/sauron/reference/language/#placeholder-types. Whether a value is quoted is the sentence's choice: keep the quotes the sentence shows (https://raitonbl.github.io/sauron/reference/language/#quoting).
4. A placeholder whose type the configuration or a plugin defines takes the values that type allows: https://raitonbl.github.io/sauron/reference/language/#custom-placeholders.
5. A value that changes between runs (a version, a project path, a date) is a dynamic value: [dynamic values](dynamic-values.md).
6. Tables under a step (jobs, variables) keep the header the sentence's example shows.
7. Validate: [validate, run and debug](validate-run-debug.md).

## Scenarios that must run in order

A group is the tag `@sauron_group_<name>` (https://raitonbl.github.io/sauron/concepts/units-of-test/#units-of-test, which says how groups order scenarios and where the tag may go). Steps: https://raitonbl.github.io/sauron/tasks/run-scenarios-in-order/.

1. Tag only the scenarios that depend on each other.
2. Validate: what a group may not do is reported there.

## What a scenario never holds

- The Git host, the engine, a timeout or a credential: the configuration holds them (https://raitonbl.github.io/sauron/concepts/configuration/).
- A step reworded by hand. Copy it from the vocabulary.
