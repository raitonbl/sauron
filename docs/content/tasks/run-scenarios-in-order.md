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

Where the tag may go, how a group orders its scenarios and shares the run's slots, and which group names are errors, is in [Units of test](@/concepts/units-of-test.md#units-of-test).

## Give the run its parameters

The steps read {% raw %}`{{ .Parameters.project }}`{% endraw %} and {% raw %}`{{ .Parameters.version }}`{% endraw %}, two of the run's [parameters](@/concepts/configuration.md#parameters); **Dynamic values** under [The language](@/reference/language.md#the-language) says what a missing one does. `validate` checks no dynamic value and takes no `--parameter`; `run` takes them:

1. Run the collection with its parameters:

   ```sh
   sauron run --config sauron.yaml --parameter project=group/x --parameter version=1.4.0 smoke report
   ```

## What's next

- [Units of test](@/concepts/units-of-test.md): how the groups and the scenarios in no group share the run's slots.
- [Language](@/reference/language.md#dynamic-values): the dynamic values a step may read.
