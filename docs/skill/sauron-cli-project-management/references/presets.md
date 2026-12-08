# Presets

Concept: https://raitonbl.github.io/sauron/concepts/units-of-test/#presets. File: https://raitonbl.github.io/sauron/reference/configuration/#preset-files.

- The tag is `@sauron_preset_<name>` (https://raitonbl.github.io/sauron/concepts/units-of-test/#presets). Where it may go, which tag wins and which names are allowed: that page.
- The file is `<name>.preset.yaml` or `<name>.preset.json` (https://raitonbl.github.io/sauron/reference/configuration/#preset-files).
- A value given to the run wins over the preset ([values and parameters](values-and-parameters.md)).

## Read the presets

MCP: `list_project_presets`, and `read_project_file` for one file; what each returns: https://raitonbl.github.io/sauron/concepts/ai-agents/#the-tools. CLI: read the preset files in the project's folder.

## Create, change, rename or remove

MCP (a local project or a Git project, the same way):

1. Create: `create_project_preset` with the project, the name and the values.
2. Change values or rename: `update_project_preset`.
3. Remove: `remove_project_preset`. Ask first: it acts at once. When scenarios still carry its tag, tell the user before removing it.
4. Tag the scenarios that should read it, in their feature files.
5. Validate.

CLI only:

1. Copy the header of the example in https://raitonbl.github.io/sauron/reference/configuration/#preset-files into `<name>.preset.yaml` in a local project's folder, and set the values under its spec.
2. Tag the scenarios, then validate.

In a Git project, read what a fetch does to preset files (https://raitonbl.github.io/sauron/concepts/ai-agents/#writing-feature-files) and tell the user before a fetch.

## Never

- A secret in a preset file.
- A preset used for anything but parameter values (https://raitonbl.github.io/sauron/concepts/units-of-test/#presets).
