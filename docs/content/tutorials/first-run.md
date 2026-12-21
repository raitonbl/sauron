+++
title = "First run"
description = "From the built binary to a report: write the smallest configuration and one feature file, check the file with check, run it and read the verdict."
weight = 10

[extra]
kind = "tutorial"
audience = ["operator"]
+++

A run needs four things: the binary, a configuration file, a feature file and the repository's token. `sauron check` checks the feature file first, with no token and no call to the Git host.

## Objectives

- Write the smallest configuration: one repository, and its own CI as the engine.
- Write a feature file with one scenario.
- Check the feature file with `sauron check`.
- Run it with `sauron run`.
- Read the verdict and the report directory.

## Before you begin

- The `sauron` binary: [Getting started](@/getting-started/_index.md) builds and checks it.
- A project on GitLab or GitHub that the scenario may change, and a token for it, with the permissions of [Permissions](@/reference/permissions.md).

## Write the configuration

The configuration is a YAML file. It opens with a header, and every setting goes under `spec`. The smallest useful one names the repository and one engine, the repository's own CI:

```yaml
apiVersion: sauron.raitonbl.github.io/v1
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

The token is not in the file: `run` reads it from `SAURON_REPOSITORY_TOKEN` or from `--repository-token`. Prefer the variable: the token is then neither in a file that may be committed nor in your shell history, as `--repository-token` puts it. Without it `run` fails with `config: invalid: repository: a token is required: set repository.token, --repository-token or the SAURON_REPOSITORY_TOKEN environment variable`. [What a command needs](@/concepts/configuration.md#what-a-command-needs) lists the commands that need no token.

## Write a feature file

A feature file ends in `.feature`. Each step is a sentence of Sauron's vocabulary: [Language](@/reference/language.md) lists them for your repository and engine. This scenario opens a merge request and expects the repository's CI to start a workflow:

```gherkin
Feature: Merge request pipeline

  Scenario: A merge request starts a workflow
    Given the project "group/x"
    And the branch "develop"
    When a merge request is opened into "main"
    Then a workflow should be triggered
```

Replace the project and the branches with your own. What else the scenario leaves to the configuration is in [Units of test](@/concepts/units-of-test.md).

## Validate it

```sh
sauron check --config sauron.yaml -d merge_request.feature
```

```text
OK
```

`check` prints `OK` when every feature file is valid. Otherwise it prints `INVALID` and one line per problem, `<path>:<line> <TYPE> <reason>`, such as `merge_request.feature:3 UNDEFINED-STEP no sentence matches "…"`, and exits with status 1: see [Exit status](@/reference/commands.md#exit-status). A step that no sentence matches is one of those problems, so check your sentences against the vocabulary (`sauron show vocabulary`).

## Run it

```sh
export SAURON_REPOSITORY_TOKEN=<token>
sauron run --config sauron.yaml --name first-run -d merge_request.feature --report report
```

The [report directory](@/reference/report-directory.md#report-directory) is made when it does not exist. While the run goes, the error output carries one plain line when it starts (`sauron: RUNNING  1 scenario in 1 feature`) and one for each scenario that finishes, such as `PASSED     A merge request starts a workflow  merge_request.feature:3  1/1  12.4s`. At the end the output holds the totals line, such as `sauron: COMPLETE  1 passed, 0 failed  12.4s`, then `Report: report`. The command exits with status 1 when the feature file did not pass: see [Exit status](@/reference/commands.md#exit-status), and [`sauron run`](@/reference/commands.md#sauron-run) for the lines.

Whatever the outcome, the scenario cleans up: the branches it created are deleted, and the merge requests it opened are closed unless `execution.post_execution_cleanup.enabled` is `false`.

## Read the report

One verdict for the feature file, and a folder of evidence for the scenario:

```text
report/
├── overview.yaml
├── traces.jsonl
├── logs.jsonl
└── merge_request/A-merge-request-starts-a-workflow/
    ├── scenario.yaml
    ├── bdd.txt
    ├── traces.jsonl
    └── logs.jsonl
```

The output is for people; a script reads the report, and [Report directory](@/reference/report-directory.md) says what each file of the tree holds.

## What's next

- {{ <ref id="FEAT-01" /> }}: the same steps, with a feature file of your own; {{ <ref id="FEAT-03" /> }}: the check before it.
- [Run a project](@/tasks/run-a-project.md): run several feature files in one command.
- [Configuration](@/reference/configuration.md): change more than the repository and the engine.
- [Report directory](@/reference/report-directory.md): the files of the report, and how a script reads them.
- [The language](@/concepts/the-language.md): write more than one step, with the sentence groups, placeholders and dynamic values.
