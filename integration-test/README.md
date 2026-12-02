# Sauron integration tests

`github.com/raitonbl/sauron/integration-test` runs the built `sauron` binary against its fixtures, as a user would. What Sauron is and the other modules are in the root [README](../README.md); the rules this module follows are in [CONSTITUTION.md](CONSTITUTION.md), on top of the root [CONSTITUTION](../CONSTITUTION.md).

## What it checks and how

- A black box: the tests (`cli_test.go`) execute the binary and check its output, exit status and report, such as `sauron version`, `sauron validate` of collections and feature files, `sauron run` of a local project folder (with `--scenario` selection), of a feature file and of a local bare repository (`--type git`), `sauron show vocabulary`, `sauron export vocabulary`, and `sauron export commands` and `sauron export configuration` (whose output holds no secret value). They import neither `cli` nor `plugin-sdk`.
- Every run gets a `SAURON_HOME` of its own (a temporary folder); the tests check that `sauron run` writes no execution history and adds no project there.
- A server a run needs is served by the test itself, in-process (`httptest`), and reaches the run as a test parameter: `download.feature` downloads from `--parameter base=<server URL>`.
- `SAURON_BINARY` names the binary; by default `../cli/bin/sauron`, which `make cli/build` produces (`make cli/compile` is the same binary without the web app).
- It will run against the public GitHub service; that setup is still to do.

## `testdata/`

- `testdata/collection/<name>/` holds local projects (a folder with an `index.yaml`); a Git project is a bare repository the test builds from one with the host `git`;
- `testdata/singleton/` holds single feature files such as `broken.feature` (a syntax error) and `undefined.feature` (a step no sentence matches);
- `testdata/sauron.yaml` is the configuration every `run` takes: its repository is a local port nothing listens on, so no test reaches the network.

## Running it

From the repo root:

```sh
make integration-test/test  # needs make cli/compile first, or SAURON_BINARY=<path>
```

## CI

`ci.yaml` calls `.github/workflows/integration-test.yaml` (see the root [CI](../README.md#ci) for when): after `cli.yaml`, it runs the integration tests on the `linux_amd64` binary `cli.yaml` built and scanned (the `binary-artifact` input). Started on its own from the Actions tab, it builds the CLI first.
