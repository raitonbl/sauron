# Project layout

A project is a folder of feature files with the files that describe it. What a project is, and which files count: https://raitonbl.github.io/sauron/concepts/units-of-test/#units-of-test.

## The files

These names are fixed (https://raitonbl.github.io/sauron/reference/configuration/#project-files):

- `*.feature`: the feature files, directly in the project's folder or in a folder one level down; a tool or command names one by its path in the project, `a.feature` or `sub/a.feature`.
- `index.yaml` or `index.json`: the index (https://raitonbl.github.io/sauron/reference/configuration/#index-file).
- `values.yaml` or `values.json`: the values file (https://raitonbl.github.io/sauron/reference/configuration/#values-file).
- `<name>.preset.yaml` or `<name>.preset.json`: a preset file (https://raitonbl.github.io/sauron/reference/configuration/#preset-files).

## Local or Git

Read https://raitonbl.github.io/sauron/concepts/projects/#local-and-git, then:

1. MCP: `get_project` returns the project and its path. CLI: the user names the folder, or the Git URI for `sauron run --type git`.
2. **A local project:** edit its files in its folder.
3. **A Git project:** ask for the user's own checkout of the repository and edit there, never in Sauron's clone. After the user pushes, MCP: `fetch_project` (ask first). How an agent writes feature files: https://raitonbl.github.io/sauron/concepts/ai-agents/#writing-feature-files.

## Create a local project

1. Find Sauron's home. MCP: `get_info`. CLI: https://raitonbl.github.io/sauron/reference/configuration/#home.
2. Make the project's folder where local projects live: https://raitonbl.github.io/sauron/concepts/projects/#where-projects-live.
3. Copy `assets/example-project/index.yaml` into it and change its description and parameters. Every key it may hold: https://raitonbl.github.io/sauron/reference/configuration/#index-file.
4. Write the first feature file with [writing scenarios](writing-scenarios.md).
5. Validate it with [validate, run and debug](validate-run-debug.md). MCP: then `list_projects`.

Where a project must be for the web app and the MCP tools to list it: https://raitonbl.github.io/sauron/concepts/projects/#adding-a-project.

## Add a Git project

MCP: `add_project`. Ask first for the URI, the ref and the folder of the repository that holds the project; what is refused: https://raitonbl.github.io/sauron/concepts/projects/#adding-a-project. CLI only: `sauron run --type git` (https://raitonbl.github.io/sauron/reference/commands/#sauron-run).
