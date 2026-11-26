+++
title = "Your first run"
description = "From the built binary to a report: write the smallest configuration and one feature file, check the file with validate, run it and read the verdict."
weight = 1

[extra]
kind = "narrative"
audience = ["operator"]
level = "detail"
+++

{% <takeaways> %}
- Four things make a run: the binary, a configuration file, a feature file and the repository's token.
- `sauron validate` checks the feature file first, with no token and no call to the Git host.
- `sauron run` gives the feature file one verdict and leaves its evidence in the report directory.
{% </takeaways> %}

## What you need

- The `sauron` binary. From the root of Sauron's source tree, `make cli/build` writes it to `cli/bin/sauron`; `go install` does not work, because the CLI builds against the sibling plugin SDK.
- A project on GitLab or GitHub that the scenario may change, and a token for it.

Check the binary with `sauron version`, which prints its name, version and commit:

```text
sauron 0.0.1-SNAPSHOT (<commit>)
```

## Write the configuration

The configuration is a YAML file. It opens with a header, and every setting goes under `spec`. The smallest useful one names the repository and one engine, the repository's own CI:

```yaml
apiVersion: sauron.delfimarime.github.io/v1alpha1
kind: Configuration
spec:
  repository:
    kind: gitlab
    url: https://gitlab.example.com
  engines:
    ci:
      $ref: repository
      default: true
```

The token is not in the file: `run` reads it from `SAURON_REPOSITORY_TOKEN` or from `--repository-token`. Prefer the variable: the token is then neither in a file that may be committed nor in your shell history, as `--repository-token` puts it. Without it `run` fails with `config: invalid: repository: a token is required: set repository.token, --repository-token or the SAURON_REPOSITORY_TOKEN environment variable`. `validate` and `vocabulary` need none.

## Write a feature file

A feature file ends in `.feature`. Each step is a sentence of Sauron's vocabulary: [The vocabulary](@/use/vocabulary.md) lists them for your repository and engine. This scenario opens a merge request and expects the repository's CI to start a workflow:

```gherkin
Feature: Merge request pipeline

  Scenario: A merge request starts a workflow
    Given the project "group/x"
    And the branch "develop"
    When a merge request is opened into "main"
    Then a workflow should be triggered
```

Replace the project and the branches with your own. The scenario never names the Git host or the engine: the configuration does.

## Validate it

```sh
sauron validate --config sauron.yaml merge_request.feature
```

```text
ok       merge_request.feature (1 scenarios)
```

`validate` prints one verdict per feature file, `ok` or `invalid`, and exits non-zero when a file is `invalid`. It does not report a step that no sentence matches: `run` would error that scenario as not implemented, so check your sentences against the vocabulary.

## Run it

```sh
export SAURON_REPOSITORY_TOKEN=<token>
sauron run --config sauron.yaml merge_request.feature report
```

The report directory is made when it does not exist and refused, before anything runs, when it is not empty. While the run goes, a table of the scenario's progress is shown on the error output. At the end the output holds the table of every scenario that finished, then `Failures:` for each failed scenario, where it stopped and its error, then the totals and `Report: report`. The command exits non-zero when the feature file did not pass.

Whatever the outcome, the scenario cleans up: the branches it created are deleted, and the merge requests it opened are closed unless `execution.post_execution_cleanup.enabled` is `false`.

## What you get

One verdict for the feature file, and a folder of evidence for the scenario:

```text
report/
├── overview.yaml
├── traces.jsonl
├── logs.jsonl
└── merge_request/A-merge-request-starts-a-workflow/
    ├── overview.yaml
    ├── bdd.txt
    ├── traces.jsonl
    └── logs.jsonl
```

The output is for people; a script reads the run's `overview.yaml`, whose `verdict` is `passed` or `failed` once the run has finished. The same steps, with a feature file of your own, are {{ <ref id="FEAT-01" /> }}, and the check before it is {{ <ref id="FEAT-03" /> }}. To run several feature files in one command, see [Books and groups](@/use/books-and-groups.md).

To change more than the repository and the engine, see [Configuration](@/use/configuration.md). The files of the report, and how a script reads them, are in [Reading the report](@/use/report-directory.md). Write more than one step with [Writing scenarios](@/use/language.md), which lists the sentence groups, placeholders and dynamic values.

{% <deep title="Exact rules"> %}
The source of truth is the CLI README:

- [Commands and flags](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#commands-and-flags): the arguments and flags of `run`, `validate` and `version`, the output and the signals.
- [Units of test](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#units-of-test): what a feature file is and how its scenarios run.
- [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration): the header, `repository`, `engines`, which engine runs and `execution`.
- [Report directory](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#report-directory): every file of the report and how the folders are named.
{% </deep> %}
