+++
title = "Test plan"
description = "How the integration tests check the built sauron binary: the approach, the environment, and each case as Given, When and Then with the requirements it verifies."
weight = 1

[extra]
kind = "narrative"
audience = ["product-owner", "operator", "developer"]
level = "reference"
listing = "cases"

[[extra.cases]]
id = "ITC-001"
name = "The version line"
command = "version"
given = "the built binary"
when = "you run `sauron version`"
then = [
  "it exits zero",
  "it prints one line: a name, a version and, in parentheses, a commit",
]
requirements = ["NFR-SUP-003"]

[[extra.cases]]
id = "ITC-002"
name = "A book validates"
command = "validate"
given = "a book of two feature files that parse"
when = "you run `sauron validate` on the book"
then = [
  "it exits zero",
  "it prints `ok` and the path of each of the two feature files",
]
requirements = ["REQ-F-057"]

[[extra.cases]]
id = "ITC-003"
name = "A feature file validates"
command = "validate"
given = "one feature file of that book, holding one scenario"
when = "you run `sauron validate` on the feature file"
then = [
  "it exits zero",
  "it prints `ok`, the path of the feature file and `(1 scenarios)`",
]
requirements = ["REQ-F-057"]

[[extra.cases]]
id = "ITC-004"
name = "A feature file that does not parse is invalid"
command = "validate"
given = "a feature file whose scenario holds a line that is not a step"
when = "you run `sauron validate` on the feature file"
then = [
  "it exits non-zero",
  "it prints `invalid` and the path of the feature file",
]
requirements = ["REQ-F-057"]

[[extra.cases]]
id = "ITC-005"
name = "A second path is refused"
command = "validate"
given = "a book and a feature file"
when = "you run `sauron validate` on the book and the feature file"
then = [
  "it exits non-zero",
  "it prints `accepts 1 arg(s), received 2`",
]
requirements = []

[[extra.cases]]
id = "ITC-006"
name = "A run of a book writes its report"
command = "run"
given = "a book of two feature files with one scenario each; a configuration whose repository is a local address nothing listens on; a parameter no scenario uses; a report directory that does not exist"
when = "you run `sauron run` with the configuration and the parameter, on the book and the report directory"
then = [
  "it exits non-zero",
  "it prints `Report: <report-dir>`",
  "the run's `overview.yaml` has kind `RunReport`, status `finished` and verdict `failed`",
  "each scenario has a folder `<report-dir>/<book>/<feature>/<scenario>`, named after the book, the feature file and the scenario, with an `overview.yaml` of outcome `failed` and a `bdd.txt`",
  "a scenario's `bdd.txt` holds its title and a step with its keyword as written, `And`",
  "no file of the report holds the parameter's name or its value",
]
requirements = ["REQ-F-001", "REQ-F-003", "REQ-F-009", "REQ-F-010", "REQ-F-011", "NFR-SEC-002"]

[[extra.cases]]
id = "ITC-007"
name = "A downloaded archive that matches its checksum passes"
command = "run"
given = "a local server that serves an archive and a checksum file that matches it; a feature file of one scenario that downloads the archive, checks it against the checksum file, checks its entries, saves the content of one entry and checks it in a later step that names the same URL; the server's address as a parameter"
when = "you run `sauron run` with the same offline configuration and the server's address as the parameter `base`, on the feature file and an empty report directory"
then = [
  "it exits zero",
  "it prints the scenario's row with status `Passed`, and the totals `1/1 scenarios` and `1 passed`",
  "the server served the archive once, though two steps name its URL",
]
requirements = ["REQ-F-008", "REQ-F-010", "REQ-F-011", "REQ-F-046"]

[[extra.cases]]
id = "ITC-008"
name = "A downloaded archive that does not match its checksum fails"
command = "run"
given = "the same, with a checksum file that does not match the archive"
when = "the same"
then = [
  "it exits non-zero",
  "it prints the scenario's row with status `Failed`, `Failures:` with the error that the archive has another sha256 checksum, and the totals `1/1 scenarios` and `1 failed`",
  "the server served the archive once",
]
requirements = ["REQ-F-008", "REQ-F-010", "REQ-F-011", "REQ-F-046"]
+++

## Approach

Each case runs the built `sauron` binary as a user would and checks what a user sees: what it prints, its exit status and the report directory it writes. The cases share no code with the CLI or the plugin SDK, so the binary is a black box to them.

A case is one invocation of the binary, written as Given, When and Then. It verifies a requirement when its Then lines observe the behaviour the requirement's statement asks for; [Coverage](@/quality/integration-tests/coverage.md) lists what each verified requirement leaves unobserved, and what no case reaches.

## Environment

- **The binary.** The one `make cli/build` produces, or the one `SAURON_BINARY` names.
- **Offline.** Every `sauron run` takes a configuration whose repository is a local address nothing listens on, so no case reaches the network: each step that calls the repository fails at once.
- **Local servers.** A server a run needs is one the case starts itself; its address reaches the run as a parameter, `--parameter base=<address>`.
- **In CI.** The cases run after the CLI build, on the Linux amd64 binary that build produced and scanned. Started on its own, the integration test workflow builds the CLI first.
- **Not yet.** No case runs against the public GitHub service.
