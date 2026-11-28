# Integration test constitution

The rules of the `integration-test` module. They add to the root [CONSTITUTION](../CONSTITUTION.md) and, within `integration-test`, win on conflict. What it checks and how is in [README.md](README.md).

- **Black box only.** A test runs the built `sauron` binary and checks what a user sees: its output and exit status. Nothing imports `cli` or `plugin-sdk`.
- **Fixtures follow the [`testdata/` layout](README.md#testdata)**, a collection or a single feature file each in its place; a new kind of fixture changes that layout in the README first.
