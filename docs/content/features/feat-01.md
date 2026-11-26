+++
title = "Run a feature"
description = "Sauron runs the scenarios of one feature file against the repository and engine the configuration names, cleans up after each scenario and gives the file one verdict."
weight = 1
slug = "run-a-feature"

[extra]
kind = "feature"
audience = ["product-manager", "product-owner", "operator"]
level = "detail"
id = "FEAT-01"

[taxonomies]
requirements = ["REQ-F-001", "NFR-SEC-001"]
elements = ["ctr.cli", "cmp.run.cmd", "cmp.run.discovery", "cmp.run.execution", "cmp.int.initializer", "ctr.report"]
+++

**As an** operator, **I want** to run the scenarios of one feature file against the repository and engine my configuration names, **so that** I know whether my CI behaves as the scenarios say.

```sh
sauron run --config testdata/sauron.yaml --parameter base=<server URL> testdata/singleton/download.feature <report-dir>
```

{% raw %}
```gherkin
Feature: Download

  Scenario: A downloaded archive matches its checksum file and holds the release
    When the file "{{ .Parameters.base }}/app.zip" is downloaded as "app"
    Then file "app" should match the checksum file "{{ .Parameters.base }}/SHA256SUMS"
    And archive "app" should contain "bin/app"
    And archive "app" should not contain ".env"
    And archive "app" should contain exactly:
      | entry   |
      | bin/*   |
      | VERSION |
    And archive "app" entry "VERSION" should match "^\d+\.\d+\.\d+\n$"
    When archive "app" entry "VERSION" is saved as "version"
    Then the file "{{ .Parameters.base }}/app.zip" downloaded as "release" should contain:
      | entry   |
      | bin/app |
    And archive "release" entry "VERSION" should contain "{{ .Values.version }}"
```
{% endraw %}

This is how the repository's integration tests run [download.feature](https://github.com/Delfimarime/sauron/blob/main/integration-test/testdata/singleton/download.feature), from the `integration-test` directory: the test serves `app.zip` and `SHA256SUMS` itself and gives the server's address as the parameter `base`.

{% <takeaways> %}
- One command, two arguments: the feature file and a report directory.
- The scenario says what to do and what to expect; the configuration says on which Git host and engine.
- The feature file passes when every one of its scenarios passes, and the command exits non-zero when it does not.
{% </takeaways> %}

## Behaviour

**You give a feature file and a report directory.** `sauron run <path> <report-dir>` takes both, and both are required. A file must end in `.feature`; any other file is an error. A directory is read as a book. The report directory is made when it does not exist and refused, before anything runs, when it is not empty.

**The configuration says where.** It names exactly one repository, of kind `gitlab` or `github`, and the engines, each either the repository's own CI or Argo Workflows. The scenarios of a command run on one engine: the one `--engine` names, else the one marked `default: true`, else the repository's own CI. A scenario never names its Git host or its engine. `run` needs the repository's token, from the configuration, `--repository-token` or `SAURON_REPOSITORY_TOKEN`, and fails without it.

**A run has parameters.** `--parameter name=value`, repeatable, gives the run its own values, which a scenario reads as {% raw %}`{{ .Parameters.<name> }}`{% endraw %}. They are never in the configuration file.

**Every step is a sentence.** Sauron reads the feature file before anything runs, then binds each step to a sentence of its vocabulary: [The vocabulary](@/use/vocabulary.md) lists them for each repository and engine. A step that no sentence matches errors its scenario as not implemented. A value is checked against the type of its placeholder before the step acts, and a value the type refuses fails the step, naming the placeholder. A dynamic value such as {% raw %}`{{ .Values.version }}`{% endraw %} is filled when its step runs, and a missing one fails the step.

**A scenario has a time limit.** A sentence that waits, for a workflow or a job, waits up to `execution.scenario_timeout`, 30 minutes by default. A scenario that runs out of time still cleans up.

**Scenarios do not wait for each other.** The scenarios of a feature file that are in no group may overlap and no order is guaranteed, so one may not rely on what another leaves behind. Each row of a Scenario Outline is a scenario of its own.

**Each scenario cleans up.** Passed or failed, timed out or interrupted, the branches the scenario created are deleted, and its unfinished pipelines, workflow runs and Argo workflows are cancelled or stopped. The merge requests it opened are closed unless `execution.post_execution_cleanup.enabled` is `false`. A commit on an existing branch is never undone.

**The file gets one verdict.** At the end the command prints the table of every scenario that finished, then `Failures:` with each failed scenario, where it stopped and its error, then the totals and `Report: <report-dir>`. The feature file passes when every one of its scenarios passes, and the command exits non-zero when it does not. What is printed is for people; a script reads the report's `overview.yaml`.

**Each scenario leaves its evidence.** Its report is in a folder of its own, `<report-dir>/<feature>/<scenario>/` ({{ <ref id="REQ-F-001" /> }}). No parameter is written to the report, and the configuration's credentials and the values of sensitive plugin settings read `***` in it ({{ <ref id="NFR-SEC-001" /> }}).

{% <deep title="Exact rules: flags, keys and defaults"> %}
The source of truth is the CLI README:

- [Commands and flags](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#commands-and-flags): the arguments and flags of `run`, what it prints, and its signals.
- [Units of test](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#units-of-test): what a feature file is and how its scenarios run.
- [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration): the repository, the engines, which engine runs, `execution` and the parameters.
- [The language](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-language): timing, quoting, typed values, dynamic values and the Git-only sentences.
- [Report directory](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#report-directory): every file of the report.
{% </deep> %}

{% <deep title="For engineers: where a run happens"> %}
The run is the `ExecutionService` of `cli/internal/service/execution`. It discovers the feature file, parses it before anything runs, plans its suites and runs them on godog. The integration's initializer binds each scenario's steps to the sentences. The full account is in the CLI README, under [Service layer](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#service-layer-internalservice).
{% </deep> %}

## Acceptance

- Given a feature file whose scenario passes, when `sauron run` ends, then it exits zero and prints the scenario's row with the status `Passed`. Test: `TestRunDownloadsAndChecksAFile`.
- Given a feature file whose scenario fails, when `sauron run` ends, then it exits non-zero and prints `Failures:` with the scenario's error. Test: `TestRunDownloadsAndChecksAFile`.
- Given a step that no sentence matches, when `sauron run` ends, then the scenario's status is `Undefined`, its error says the step is not implemented and the command fails. Test: `TestNewRunCmd`.
- Given a file that does not end in `.feature`, when its path is resolved, then it is an error. Test: `TestDiscoveryServiceDiscoverOnFs`.
- Given a configuration with no repository token, when `sauron run` starts, then it fails with one error line that says how to set the token. Test: `TestNewRunCmdConfiguration`.
- Given a report directory that is not empty, when `sauron run` starts, then it is refused before anything runs. Test: `TestNewRunCmdArguments`.

`TestRunDownloadsAndChecksAFile` is in [integration-test/cli_test.go](https://github.com/Delfimarime/sauron/blob/main/integration-test/cli_test.go), `TestNewRunCmd`, `TestNewRunCmdConfiguration` and `TestNewRunCmdArguments` in [cmd_run_test.go](https://github.com/Delfimarime/sauron/blob/main/cli/internal/cmd/cmd_run_test.go), and `TestDiscoveryServiceDiscoverOnFs` in [discovery_test.go](https://github.com/Delfimarime/sauron/blob/main/cli/internal/service/discovery/discovery_test.go).
