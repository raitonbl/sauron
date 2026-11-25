# Sauron integration tests

`github.com/delfimarime/sauron/integration-test` runs the built `sauron` binary against its fixtures, as a user would. What Sauron is and the other modules are in the root [README](../README.md); the rules this module follows are in [CONSTITUTION.md](CONSTITUTION.md), on top of the root [CONSTITUTION](../CONSTITUTION.md).

## What it checks and how

- A black box: the tests (`cli_test.go`) execute the binary and check its output, exit status and report, such as `sauron version`, `sauron validate` of books and feature files, and `sauron run` of a book and of a feature file. They import neither `cli` nor `plugin-sdk`.
- A server a run needs is served by the test itself, in-process (`httptest`), and reaches the run as a test parameter: `download.feature` downloads from `--parameter base=<server URL>`.
- `SAURON_BINARY` names the binary; by default `../cli/bin/sauron`, which `make cli/build` produces.
- It will run against the public GitHub service; that setup is still to do.

## `testdata/`

- `testdata/book/<name>/` holds books;
- `testdata/singleton/` holds single feature files such as `broken.feature`;
- `testdata/sauron.yaml` is the configuration every `run` takes: its repository is a local port nothing listens on, so no test reaches the network.

## Running it

From the repo root:

```sh
make integration-test/test  # needs make cli/build first, or SAURON_BINARY=<path>
```

## CI

`ci.yaml` calls `.github/workflows/integration-test.yaml` (see the root [CI](../README.md#ci) for when): after `cli.yaml`, it runs the integration tests on the `linux_amd64` binary `cli.yaml` built and scanned (the `binary-artifact` input). Started on its own from the Actions tab, it builds the CLI first.
