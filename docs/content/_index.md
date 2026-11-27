+++
title = "Sauron"
description = "Sauron is a CLI that tests CI/CD workflows (GitHub, GitLab, Argo Workflows) with scenarios written in a closed Gherkin vocabulary."
sort_by = "weight"
aliases = ["project/status/", "project/contributing/", "project/ci-pipeline/", "project/roadmap/"]

[extra.devlab.home]
blocks = [
  { type = "hero" },
  { type = "features", items = [
    { title = "Understand", description = "What Sauron is, its concepts, its features and its requirements.", path = "@/introduction/_index.md" },
    { title = "Try", description = "From the built binary to a report: a first configuration, one feature file, one run.", path = "@/use/getting-started.md" },
    { title = "Write scenarios", description = "The sentences a scenario may use, how a value is written, and how books and groups run.", path = "@/use/writing-scenarios.md" },
    { title = "Extend", description = "Add sentences of your own with a plugin.", path = "@/use/extend/_index.md" },
    { title = "Run safely", description = "The threats, the controls and the gaps that remain.", path = "@/architecture/security/_index.md" },
  ] },
]
+++
