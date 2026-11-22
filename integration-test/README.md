# Hecate integration tests

`github.com/delfimarime/hecate/integration-test` runs the built `hecate` binary against its fixtures, as a user would. What Hecate is and the other modules are in the root [README](../README.md); the rules this module follows are in [CONSTITUTION.md](CONSTITUTION.md), on top of the root [CONSTITUTION](../CONSTITUTION.md).

## What it checks and how

- A black box: the tests (`cli_test.go`) execute the binary and check its output and exit status, such as `hecate version` and `hecate validate` of books and feature files. They import neither `cli` nor `plugin-sdk`.
- `HECATE_BINARY` names the binary; by default `../cli/bin/hecate`, which `make cli/build` produces.
- It will run against the public GitHub service; that setup is still to do.

## `testdata/`

- `testdata/book/<name>/` holds books;
- `testdata/singleton/` holds single feature files such as `broken.feature`.

## Running it

From the repo root:

```sh
make integration-test/test  # needs make cli/build first, or HECATE_BINARY=<path>
```

## CI

`ci.yaml` calls `.github/workflows/integration-test.yaml` (see the root [CI](../README.md#ci) for when): after `cli.yaml`, it runs the integration tests on the `linux_amd64` binary `cli.yaml` built and scanned (the `binary-artifact` input). Started on its own from the Actions tab, it builds the CLI first.
