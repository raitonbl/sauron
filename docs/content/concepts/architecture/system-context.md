+++
title = "System context"
description = "Sauron seen from outside, by role: the people and AI agents who use it, the Git Repository Server and CI Workflow Engine it tests, the Artifactory it reads, and what a plugin checks."
weight = 10

[extra]
kind = "view"
audience = ["product-manager", "product-owner", "operator", "developer", "plugin-author", "security"]
view = "c1"
diagram = "c1-context"

[[extra.elements]]
id = "ctx.scenarioauthor"
name = "Scenario author"
type = "Person"
role = "Writes the feature files: the scenarios Sauron runs, in its closed vocabulary."
details = "Gherkin."
page = "reference/commands.md#the-vocabulary"

[[extra.elements]]
id = "ctx.operator"
name = "Operator"
type = "Person"
role = "Writes the configuration file, runs the sauron commands and reads what a run reports."
details = "The `sauron` CLI."
page = "reference/configuration.md#configuration"

[[extra.elements]]
id = "ctx.pluginauthor"
name = "Plugin author"
type = "Person"
role = "Builds a plugin binary with plugin-sdk to add sentences to the vocabulary."
details = "Go, plugin-sdk. A plugin is part of Sauron: it runs as a process of Sauron, which the CLI starts and calls."

[[extra.elements]]
id = "ctx.sauron"
name = "Sauron"
type = "Software system"
role = "Performs tests on the CI workflows of projects hosted on the Git Repository Server, through the CI Workflow Engine, to validate that the CI behaves properly."
details = "Go."

[[extra.elements]]
id = "ctx.gitserver"
name = "Git Repository Server"
type = "External system"
role = "Holds the source code of the projects under CI; also provides CI capabilities, being a CI Workflow Engine itself."
details = "GitHub, GitLab. The configuration names exactly one repository, of kind `gitlab` or `github`."
page = "reference/configuration.md#configuration"

[[extra.elements]]
id = "ctx.ciengine"
name = "CI Workflow Engine"
type = "External system"
role = "Executes CI workflows for projects hosted on the Git Repository Server."
details = "Argo Workflows; GitHub Actions and GitLab CI as the Git Repository Server's own. The scenarios of a command run on one engine: the server's own CI, or Argo Workflows, an engine of its own kind with its own address. Three sentences, the Git-only ones, need the server's own CI as the engine."
page = "reference/configuration.md#configuration"

[[extra.elements]]
id = "ctx.artifactory"
name = "Artifactory"
type = "External system"
role = "Holds the packages CI produces: npm and Maven packages, container images and files."
details = "npm, Maven, container images, files. A role, not one product: the file servers and the Maven, npm and container registries a scenario reads are each configured separately. Of an image, only the manifest and the config are read."
page = "reference/configuration.md#configuration"

[[extra.elements]]
id = "ctx.external"
name = "External system"
type = "External system"
role = "Any system a plugin lets Sauron check: a CI workflow acts on it, and a plugin's sentences check what it did."
details = "Reached through a plugin, which is part of Sauron; what the plugin lets Sauron check is the external system."

[[extra.elements]]
id = "ctx.agent"
name = "AI agent"
type = "External system"
role = "A program driven by a language model that the operator runs; it writes feature files and calls Sauron's tools."
details = "MCP, over HTTP on loopback or over standard input and output. It acts as the user who started Sauron."
page = "concepts/ai-agents.md"
+++

This view shows Sauron from outside: the three people who meet it, the AI agent an operator may run, the systems it tests and reads, and what a plugin lets it check. Sauron changes a project on the Git Repository Server, starts and follows its CI on the CI Workflow Engine, then checks what that CI left behind: packages in Artifactory or, through a plugin, any external system.

The systems are drawn by role: GitHub, GitLab, Argo Workflows and the registries are the products behind each role. [Containers](@/concepts/architecture/containers.md) opens Sauron into its containers and names the roles the Git Repository Server and Artifactory provide.

{{ <diagram src="c1-context" alt="Sauron at the centre. A scenario author writes feature files for it, an operator configures it, runs it and reads its report, and a plugin author builds plugins for it. An AI agent the operator runs writes feature files for it and calls its tools. Sauron changes branches, commits and merge requests on the Git Repository Server, starts and follows workflows on the CI Workflow Engine, reads files, packages and images from Artifactory, and checks an external system through a plugin. The CI Workflow Engine runs the CI of the projects on the Git Repository Server, publishes packages to Artifactory and acts on the external system." /> }}

The scenario author writes the feature files Sauron runs, in Gherkin. The operator writes the configuration file, runs the `sauron` commands, `sauron` itself (which serves the web app), `run`, `validate`, `mcp`, `show vocabulary`, `export vocabulary` and `version`, and reads what a run reports. An AI agent the operator runs writes feature files and calls Sauron's tools over MCP, at the web app's address or through `sauron mcp`, as the user who started Sauron. The plugin author builds plugins in Go with plugin-sdk, each adding sentences to the vocabulary; a plugin is part of Sauron, a process the CLI starts and calls, so it is not drawn beside it.

Only a run, started by `run` or by the web app, reaches the systems; `validate` and the vocabulary commands call no Git Repository Server or engine. Over HTTP, Sauron changes branches, commits and merge requests on the Git Repository Server. On the CI Workflow Engine it starts workflows and triggers jobs that wait for a person, then follows workflows, jobs, logs and artifacts. From Artifactory it downloads files and packages and reads image manifests and configs. It checks an external system through a plugin's sentences.

The rest is the CI's doing, and Sauron only observes it: the CI Workflow Engine executes the CI workflows of the projects hosted on the Git Repository Server, publishes the packages its workflows build to Artifactory, and its workflows act on the external system. Sauron sees this through the workflow it follows and through what it checks afterwards.
