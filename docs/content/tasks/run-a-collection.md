+++
title = "Run a collection"
description = "How a collection runs its feature files: one command for every feature file of a directory, and how many of its scenarios overlap."
weight = 10

[extra]
kind = "task"
audience = ["operator"]
+++

Run every feature file of a directory with one command, let scenarios overlap up to the concurrency you give `run`, and put the ones that must not overlap in a [group](@/tasks/run-scenarios-in-order.md).

## Before you begin

A configuration that names your repository, your engine and your plugins ([Configuration](@/reference/configuration.md)), as in [First run](@/tutorials/first-run.md). `sauron show vocabulary` lists the sentences you may use with it, and needs no token ([Language](@/reference/language.md)). To run feature files together, a directory that holds them.

## Run a collection {#collections-and-groups}

`run` and `validate` take the {{ <term id="collection" text="collection" /> }} as their path:

1. Check the collection:

   ```sh
   sauron validate --config sauron.yaml smoke
   ```

   ```text
   OK
   ```

How the run judges each feature file, and where its report puts each scenario, is in [Units of test](@/concepts/units-of-test.md#units-of-test). {{ <ref id="FEAT-02" /> }} runs this collection.

## Choose how many scenarios overlap

The scenarios in no group may overlap, up to the run's number of slots, N, which you set with `run --concurrency <n>`: [`sauron run`](@/reference/commands.md#sauron-run) gives its default and its range.

1. Run the collection with its number of slots:

   ```sh
   sauron run --config sauron.yaml --concurrency 2 smoke report
   ```

How the scenarios share the slots, and what they may not assume of each other, is in [Units of test](@/concepts/units-of-test.md#units-of-test).

## The result

Steps from your configuration's vocabulary, their values checked before they act. A verdict for each feature file, the progress of the whole run on the error output, and one report directory with a folder per scenario. When you press Ctrl-C once, the run drains: the scenarios still waiting are skipped, and the ones running finish and clean up.

## What's next

- [Commands](@/reference/commands.md): the commands, their flags and the signals; the run's concurrency is a flag of `run`.
- [Configuration](@/reference/configuration.md): the settings.
- [Report directory](@/reference/report-directory.md): what each folder and file of a collection's report holds.
- [Run scenarios in order](@/tasks/run-scenarios-in-order.md): the scenarios that must not overlap.
