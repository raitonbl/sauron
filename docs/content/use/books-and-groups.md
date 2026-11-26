+++
title = "Books and groups"
description = "Run every feature file of a directory with one command, let scenarios overlap up to the concurrency you set, and put the ones that must not overlap in a group."
weight = 4

[extra]
kind = "narrative"
audience = ["operator"]
level = "detail"
+++

{% <takeaways> %}
- A book is a directory of feature files; one command runs them all, and each file gets its own verdict.
- Scenarios in no group run in parallel, up to the concurrency you configure, in no guaranteed order.
- A scenario tagged `@sauron_group_<name>` runs one at a time with the others of its group, in the order written.
{% </takeaways> %}

## What you need

A configuration, as in [Your first run](@/use/first-run.md), and a directory that holds the feature files you want to run together.

## Run a book

A book is the `.feature` files directly inside a directory. Its subdirectories and other files are ignored, and a directory with no feature file is an error. `run` and `validate` take the book as their path:

```sh
sauron validate --config sauron.yaml smoke
```

```text
ok       smoke/merge_request.feature (1 scenarios)
ok       smoke/release.feature (1 scenarios)
```

Each feature file is a unit of its own with its own verdict: it passes when every one of its scenarios passes, and the run passes when every feature file does. The report has a folder per scenario, `<report-dir>/<book>/<feature>/<scenario>/`, and the results keep the order written. {{ <ref id="FEAT-02" /> }} runs this book.

## Choose how many scenarios overlap

The scenarios in no group may overlap. `execution.concurrency` is the run's number of permits, N. It is 1 by default, and one per CPU when it is 0 or below:

```yaml
spec:
  execution:
    concurrency: 2
```

An engine may set a `concurrency` of its own, at least 1. When it is the selected engine, it lowers the run's number, so no more scenarios than that run at once. Here the Argo engine of the CLI README runs one scenario at a time:

```yaml
spec:
  engines:
    argo:
      kind: argo-workflows
      url: https://argo.example.com
      namespace: ci
      refParameter: revision
      concurrency: 1
```

While a scenario waits for its turn it shows `Waiting`. No order is guaranteed, and the scenarios of one feature file may overlap, so a scenario may not assume an order or rely on what another leaves behind. Each row of a Scenario Outline is a scenario of its own.

## Put scenarios in a group

A group is for the scenarios that must run one after another. Tag a scenario with `@sauron_group_<name>`:

{% raw %}
```gherkin
@sauron_group_release
Scenario: Release publishes the version from the commit
  Given the project "{{ .Parameters.project }}"
  And a new branch matching "release/*" based on "main"
  And the npm package version is staged as "{{ .Parameters.version }}"
  When a commit is pushed
  Then job "publish" log should contain "{{ .Parameters.version }}"
  And job "publish" log should contain "{{ .Git.Commit.ShortSHA | upper }}"
```
{% endraw %}

- The tag may be on the Feature, a Rule, the Scenario or Outline, or an Examples table.
- A group's scenarios run one after another in the order written, across the feature files of the run, taken in path order.
- A group holds one of the run's permits for its whole life. Groups get their permits first, in the order of their names, then the scenarios in no group, which run at most N minus the number of groups at once, and never fewer than one.
- A scenario in two different groups is an error, and so is a group name with a `,`, a `~` or a `&&`. `run` fails before any scenario runs, and `validate` reports it for its file.

The steps read {% raw %}`{{ .Parameters.project }}`{% endraw %} and {% raw %}`{{ .Parameters.version }}`{% endraw %}: values of the run, which you give with the repeatable `--parameter name=value` or with `SAURON_PARAMETER_<NAME>`, never in the configuration file. A missing value fails the step, naming it; there is no default. `validate` checks no dynamic value and takes no `--parameter`; `run` takes them:

```sh
sauron run --config sauron.yaml --parameter project=group/x --parameter version=1.4.0 smoke report
```

## What you get

A verdict for each feature file, the progress of the whole run on the error output, and one report directory with a folder per scenario. When you press Ctrl-C once, the run drains: the scenarios still waiting are skipped, and the ones running finish and clean up. [Commands](@/use/commands.md) lists the signals.

The keys execution.concurrency and an engine's concurrency are set in [Configuration](@/use/configuration.md). What each folder and file of a book's report holds is in [Reading the report](@/use/report-directory.md).

{% <deep title="Exact rules"> %}
The source of truth is the CLI README:

- [Units of test](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#units-of-test): a book, a feature file, how many scenarios run at once and how a group runs.
- [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration): `execution` and an engine's `concurrency`.
- [Report directory](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#report-directory): the folders of a book's report and their names.
{% </deep> %}
