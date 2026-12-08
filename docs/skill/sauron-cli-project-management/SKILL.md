---
name: sauron-cli-project-management
description: Writes, validates and runs Sauron projects, the Gherkin feature files that test GitLab and GitHub CI pipelines, through Sauron's MCP tools or the sauron command line. Use when the user asks to create or change a Sauron project, write or fix a .feature scenario for Sauron, add parameters, shared values or presets, fix a sauron validate problem such as UNDEFINED-STEP, or start, watch and debug a Sauron execution. Do not use for Gherkin, Cucumber or BDD work outside Sauron, for writing the pipeline files themselves (.gitlab-ci.yml, GitHub Actions workflows, Argo templates), for installing or configuring Sauron (its configuration file, tokens, plugins), or for building a Sauron plugin.
compatibility: Needs Sauron's MCP tools connected to the agent, or the sauron binary on the PATH.
metadata:
  mcp-server: sauron
---

# Sauron project management

This skill is the procedure for a Sauron project. What Sauron is: https://raitonbl.github.io/sauron/concepts/overview/. Every fact the skill does not state lives on the documentation site at https://raitonbl.github.io/sauron/ and is read there, never guessed.

## Critical rules

1. **Never type a step from memory.** Read the live vocabulary first (`get_vocabulary`, or `sauron show vocabulary`) and copy a sentence from it, filling its placeholders. What the vocabulary depends on: https://raitonbl.github.io/sauron/concepts/the-language/.
2. **Validate after every edit,** and before any run. A project is done when validation reports no problem.
3. **Ask before you start an execution.** What a run does: https://raitonbl.github.io/sauron/concepts/ai-agents/#the-tools. Say which project, which scenarios and which parameter values, and wait for a yes.
4. **Ask before a tool or command that acts at once:** removing a project, a preset or an execution, cancelling an execution, and fetching or switching a Git project. See https://raitonbl.github.io/sauron/concepts/ai-agents/#acting-without-confirmation.
5. **Never write a secret** in a feature file, an index, a values file or a preset file. A secret belongs to the configuration, which this skill does not edit.
6. **Edit a Git project in the user's own checkout,** never in Sauron's clone: push, then fetch the project. Presets are the exception, written with the preset tools.
7. **When a fact is not here, open its page.** Each reference file names the page that holds what it needs.

## Choose the path

Both paths do the same work; use the first one that is available.

- **MCP:** the agent has Sauron's tools (`get_info` answers). Follow the MCP steps of each reference file.
- **CLI only:** `sauron version` runs in a shell. Follow the CLI steps. Every CLI command that reads a vocabulary or validates needs the user's configuration and an engine: https://raitonbl.github.io/sauron/concepts/configuration/#what-a-command-needs.
- **Neither:** stop and point the user to https://raitonbl.github.io/sauron/tasks/connect-an-mcp-client/ or https://raitonbl.github.io/sauron/getting-started/.

## Workflow

1. **Find the project.** MCP: `list_projects`, then `get_project` for its path. CLI: the folder the user names. Read [project layout](references/project-layout.md) to tell a local project from a Git one and to create a new one.
2. **Read the vocabulary.** MCP: `get_vocabulary`. CLI: `sauron show vocabulary --format yaml`. Keep it for the session; read it again when the configuration changes.
3. **Write or change scenarios** with [writing scenarios](references/writing-scenarios.md), and use [dynamic values](references/dynamic-values.md) for anything that changes between runs.
4. **Give the scenarios their values** with [values and parameters](references/values-and-parameters.md); use [presets](references/presets.md) when scenarios for different stages share one run.
5. **Validate, then fix every problem** with [validate, run and debug](references/validate-run-debug.md). Repeat until it reports no problem.
6. **Run only when the user asks,** after rule 3, and follow the execution to its end with the same reference file.
7. **Before you finish,** check [anti-patterns](references/anti-patterns.md).

[MCP tools](references/mcp-tools.md) maps each step to its tool.

## Example project

`assets/example-project/` is a small valid project: an index file and two feature files, one of which reads parameters. Copy its index file as the start of a new project's index, and read its feature files to see the shape of a scenario. Its sentences are an example only: a step you write still comes from the user's vocabulary.

## Troubleshooting

- **Validation reports UNDEFINED-STEP:** what it means: https://raitonbl.github.io/sauron/reference/commands/#sauron-validate. Find the closest sentence in the vocabulary and copy it; do not reword it by hand.
- **The vocabulary lacks a sentence the user needs:** say so. Where sentences come from: https://raitonbl.github.io/sauron/concepts/plugins/.
- **`sauron` refuses to load the configuration:** the configuration is the user's to fix: https://raitonbl.github.io/sauron/reference/configuration/#configuration.
