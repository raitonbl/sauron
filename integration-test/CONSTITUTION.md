# Integration test constitution

The rules of the `integration-test` module, by the pillars of the root [CONSTITUTION](../CONSTITUTION.md), which they add to and, within `integration-test`, win over. What it checks and how is in [README.md](README.md).

## V. Architecture and dependency management

### Mandatory

- **Nothing imports `cli` or `plugin-sdk`** (`integration-test/go.mod` requires neither module).

### Verification

`go build` refuses an import its `go.mod` does not require.

## VIII. Testing and quality

### Mandatory

- **Black box only.** A test runs the built `sauron` binary and checks what a user sees: its output and exit status (review).
- **A fixture is a collection or a single feature file,** each in the place the `testdata/` layout gives its kind (review).

### Verification

`make integration-test/test` runs the tests, in `integration-test.yaml`'s `test` job. Their shape is checked in review.

## X. Documentation and decision traceability

### Mandatory

- **A new kind of fixture changes the `testdata/` layout in the README first** (review).

### Verification

Review.
