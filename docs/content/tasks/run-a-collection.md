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

A configuration that names your repository, your engine and your plugins ([Configuration reference](@/use/configuration.md)), as in [Getting started](@/use/getting-started.md). `sauron show vocabulary` lists the sentences you may use with it, and needs no token ([Language](@/reference/language.md)). To run feature files together, a directory that holds them.

## Run a collection {#collections-and-groups}

A collection is the `.feature` files directly inside a directory. Its subdirectories and other files are ignored, and a directory with no feature file is an error. `run` and `validate` take the collection as their path:

1. Check the collection:

   ```sh
   sauron validate --config sauron.yaml smoke
   ```

   ```text
   OK
   ```

Each feature file is a unit of its own with its own verdict: it passes when every one of its scenarios passes, and the run passes when every feature file does. The report has a folder per scenario, `<report-dir>/<collection>/<feature>/<scenario>/`, and the results keep the order written. {{ <ref id="FEAT-02" /> }} runs this collection.

## Choose how many scenarios overlap

The scenarios in no group may overlap. `run --concurrency <n>` is the run's number of slots, N: the most scenarios that run at once. It is 1 by default, and at most the machine's logical CPUs (see [Commands and flags](@/use/commands.md#commands-and-flags)). The web app's execution gives it as its maximum concurrency. It is not a configuration key.

1. Run the collection with its number of slots:

   ```sh
   sauron run --config sauron.yaml --concurrency 2 smoke report
   ```

While a scenario waits for its turn it shows `WAITING`. No order is guaranteed, and the scenarios of one feature file may overlap, so a scenario may not assume an order or rely on what another leaves behind. Each row of a Scenario Outline is a scenario of its own.

## The result

Steps from your configuration's vocabulary, their values checked before they act. A verdict for each feature file, the progress of the whole run on the error output, and one report directory with a folder per scenario. When you press Ctrl-C once, the run drains: the scenarios still waiting are skipped, and the ones running finish and clean up.

## What's next

- [Commands reference](@/use/commands.md): the commands, their flags and the signals; the run's concurrency is a flag of `run`.
- [Configuration reference](@/use/configuration.md): the settings.
- [Report and telemetry](@/use/report-and-telemetry.md): what each folder and file of a collection's report holds.
- [Run scenarios in order](@/tasks/run-scenarios-in-order.md): the scenarios that must not overlap.
