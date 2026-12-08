# Values and parameters

A scenario reads a parameter through a dynamic value (see [dynamic values](dynamic-values.md)). What the index and the values file hold: https://raitonbl.github.io/sauron/reference/configuration/#project-files. Concepts: https://raitonbl.github.io/sauron/concepts/configuration/#parameters.

## Which value a scenario gets

The order, first wins (https://raitonbl.github.io/sauron/reference/configuration/#parameters):

1. The value given to the run: `--parameter`, or the execution's request.
2. The scenario's preset (see [presets](presets.md)).
3. The values file; for a Git project, a value set in the web app comes first.
4. The index's default.

## Read what a project has

1. MCP: `list_project_parameters`, and `read_project_file` for the index or the values file; what each returns: https://raitonbl.github.io/sauron/concepts/ai-agents/#the-tools. CLI: read `index.yaml` and `values.yaml` in the project's folder.
2. Declare in the index every parameter a scenario reads.

## Turn a fixed value into a typed parameter

When the user wants a value that changes per environment (a version, a project path):

1. Pick a name: https://raitonbl.github.io/sauron/reference/configuration/#parameters says which names are allowed.
2. Declare it in the index under its parameters, with a type, a default when one is safe, and a description. The keywords a type takes: https://raitonbl.github.io/sauron/reference/configuration/#types.
3. Replace the fixed value in each step with the dynamic value that reads the parameter.
4. Put a shared, non-secret value in the values file when the default does not fit every run. Never a secret.
5. Validate.

## Give a value for one run

MCP: in the `parameters` of `start_execution`. CLI: `--parameter name=value`, repeatable (https://raitonbl.github.io/sauron/reference/commands/#sauron-run). Never write a one-run value back into the values file.
