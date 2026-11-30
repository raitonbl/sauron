+++
title = "Run scenarios in order"
description = "How a group orders its scenarios: tag the ones that must run one after another, and give the run the parameters their steps read."
weight = 20

[extra]
kind = "task"
audience = ["operator"]
+++

A group is for the scenarios that must run one after another.

## Before you begin

A collection you can run, as in [Run a collection](@/tasks/run-a-collection.md).

## Put scenarios in a group

{% raw %}
1. Tag a scenario with `@sauron_group_<name>`:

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
- A group runs one scenario at a time, and the groups and the scenarios in no group share the run's N slots: a scenario runs only while it holds one, and the scenarios in no group run up to N at once.
- A scenario in two different groups is an error, and so is a group name with a `,`, a `~` or a `&&`. `run` fails before any scenario runs, and `validate` reports it for its file.

## Give the run its parameters

The steps read {% raw %}`{{ .Parameters.project }}`{% endraw %} and {% raw %}`{{ .Parameters.version }}`{% endraw %}: values of the run, which you give with the repeatable `--parameter name=value` or with `SAURON_PARAMETER_<NAME>`, never in the configuration file. A missing value fails the step, naming it; there is no default. `validate` checks no dynamic value and takes no `--parameter`; `run` takes them:

1. Run the collection with its parameters:

   ```sh
   sauron run --config sauron.yaml --parameter project=group/x --parameter version=1.4.0 smoke report
   ```

## What's next

- [Units of test](@/concepts/units-of-test.md): how the groups and the scenarios in no group share the run's slots.
- [Language](@/reference/language.md#dynamic-values): every field a dynamic value may read.
