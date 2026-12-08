+++
title = "Install the Sauron skill"
description = "Install Sauron's skill for Claude, so that Claude lays out, writes, validates and runs your projects by the steps of these pages, in Claude Code or the Claude apps."
weight = 60

[extra]
kind = "task"
audience = ["operator"]
+++

A *skill* is a folder of instructions that Claude loads when your request matches it. Sauron's skill, `sauron-cli-project-management`, tells Claude how to lay out a [project](@/concepts/projects.md), write scenarios from your configuration's live vocabulary, give them parameters, shared values and presets, validate them, and start and follow an execution. It works through Sauron's [MCP tools](@/concepts/ai-agents.md) or, without them, the `sauron` command line. It holds the steps only: every fact it needs, it reads on the pages of this site, which it links. It asks you before it starts an execution or calls a tool that acts at once.

## Before you begin

- `sauron` installed, with its configuration in Sauron's [home](@/reference/configuration.md#home): [Getting started](@/getting-started/_index.md).
- For the MCP tools, Sauron connected to Claude: [Connect an MCP client](@/tasks/connect-an-mcp-client.md). Without them, the skill runs `sauron` in a shell.
- The skill's zip of this version of the site: [sauron-cli-project-management.zip](../../skills/sauron-cli-project-management.zip). Each GitHub Release of Sauron also carries it, as `sauron-cli-project-management-<version>-RELEASE.zip`.

## Install it in Claude Code

1. Unzip it into your personal skills folder, for every project on this computer:

   ```sh
   unzip sauron-cli-project-management.zip -d ~/.claude/skills/
   ```

   Or into `.claude/skills/` at a repository's root, for the sessions in that repository; commit it there to share it with the repository's users.

2. Check that the skill's file is at `~/.claude/skills/sauron-cli-project-management/SKILL.md` (or `.claude/skills/sauron-cli-project-management/SKILL.md`). Claude Code picks up a skill added to these folders within the running session.

3. Type `/sauron-cli-project-management` to call it by name, or ask for a Sauron task and let Claude load it.

## Install it in the Claude apps

1. In Claude, open **Customize**, then **Skills**.
2. Click **+**, then **Create skill**, then **Upload a skill**, and choose the zip.
3. Turn the skill on in your skills list.

## Check the skill

1. Ask Claude to validate one of your Sauron projects. It reads the vocabulary first, then calls `validate` or runs `sauron validate`, and reports `OK` or each problem.
2. Ask it to run the project. It names the project, the scenarios and the parameter values, and waits for your answer before it starts.
3. When a release changes the skill, download that release's zip and replace the folder, or upload it again.

## What's next

- [AI agents](@/concepts/ai-agents.md)
- [Connect an MCP client](@/tasks/connect-an-mcp-client.md)
- [Units of test](@/concepts/units-of-test.md)
- [Run a project](@/tasks/run-a-project.md)
