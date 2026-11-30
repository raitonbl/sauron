+++
title = "Getting started"
description = "From the built binary to a report: write the smallest configuration and one feature file, check the file with validate, run it and read the verdict."
weight = 1
aliases = ["use/first-run/"]

[extra]
kind = "narrative"
audience = ["operator"]
level = "detail"
+++

{% <devlab.callout type="tip" title="Takeaways"> %}
- Four things make a run: the binary, a configuration file, a feature file and the repository's token.
- `sauron validate` checks the feature file first, with no token and no call to the Git host.
- `sauron run` gives the feature file one verdict and leaves its evidence in the report directory.
{% </devlab.callout> %}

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
apiVersion: sauron.raitonbl.github.io/v1alpha1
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

The token is not in the file: `run` reads it from `SAURON_REPOSITORY_TOKEN` or from `--repository-token`. Prefer the variable: the token is then neither in a file that may be committed nor in your shell history, as `--repository-token` puts it. Without it `run` fails with `config: invalid: repository: a token is required: set repository.token, --repository-token or the SAURON_REPOSITORY_TOKEN environment variable`. `validate`, `show vocabulary` and `export vocabulary` need none.

## Write a feature file

A feature file ends in `.feature`. Each step is a sentence of Sauron's vocabulary: [Language reference](@/use/language-reference.md) lists them for your repository and engine. This scenario opens a merge request and expects the repository's CI to start a workflow:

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
OK
```

`validate` prints `OK` when every feature file is valid. Otherwise it prints `INVALID` and one line per problem, `<path>:<line> <TYPE> <reason>`, such as `merge_request.feature:3 UNDEFINED-STEP no sentence matches "…"`, and exits with status 1: see [Exit status](@/use/commands.md#exit-status). A step that no sentence matches is one of those problems, so check your sentences against the vocabulary (`sauron show vocabulary`).

## Run it

```sh
export SAURON_REPOSITORY_TOKEN=<token>
sauron run --config sauron.yaml merge_request.feature report
```

The report directory is made when it does not exist and refused, before anything runs, when it is not empty. While the run goes, the error output carries one plain line when it starts (`sauron: RUNNING  1 scenario in 1 feature`) and one for each scenario that finishes, such as `PASSED     A merge request starts a workflow  merge_request.feature:3  1/1  12.4s`. At the end the output holds the totals line, such as `sauron: PASSED  1 passed, 0 failed  12.4s`, then `Report: report`. The command exits with status 1 when the feature file did not pass: see [Exit status](@/use/commands.md#exit-status), and [Commands and flags](@/use/commands.md#commands-and-flags) for the lines.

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

The output is for people; a script reads the run's `overview.yaml`, whose `verdict` is `passed` or `failed` once the run has finished. The same steps, with a feature file of your own, are {{ <ref id="FEAT-01" /> }}, and the check before it is {{ <ref id="FEAT-03" /> }}. To run several feature files in one command, see [Books and groups](@/use/writing-scenarios.md#collections-and-groups).

To change more than the repository and the engine, see [Configuration reference](@/use/configuration.md). The files of the report, and how a script reads them, are in [Report and telemetry](@/use/report-and-telemetry.md). Write more than one step with [Writing scenarios](@/use/writing-scenarios.md), which lists the sentence groups, placeholders and dynamic values.
