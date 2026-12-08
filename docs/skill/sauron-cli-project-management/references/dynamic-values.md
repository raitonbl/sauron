# Dynamic values

Any value of a step, a table cell or a docstring may hold a template. How a template is written, what it may call and when it fails: https://raitonbl.github.io/sauron/reference/language/#dynamic-values-in-a-step.

## Steps

1. Find the field in the vocabulary: its dynamic values section lists every field a template may read (MCP: `get_vocabulary`; CLI: `sauron show vocabulary`). The same list, for every Git host and engine: https://raitonbl.github.io/sauron/reference/language/#dynamic-values.
2. A parameter is read by its name, as the language page shows; declare it in the index first ([values and parameters](values-and-parameters.md)).
3. Copy the field's name as the vocabulary writes it. Which fields exist only after a step ran, and what a filled value must still be: the language page above.
4. Validate, then fix what it reports about a template.

## In a preset file

A preset's value may hold a template too, with fewer fields: https://raitonbl.github.io/sauron/reference/configuration/#preset-files says which. See [presets](presets.md).
