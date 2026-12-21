# Validate, run and debug

## Validate

1. MCP: `validate` with the project (and `scenario` to narrow it). CLI: `sauron check -d <path>` (https://raitonbl.github.io/sauron/reference/commands/#sauron-check).
2. Read the result; its form: https://raitonbl.github.io/sauron/reference/commands/#sauron-check.
3. Fix each problem it reports. What each type means: https://raitonbl.github.io/sauron/reference/commands/#sauron-check. A problem of the index, the values file or a preset file: https://raitonbl.github.io/sauron/reference/configuration/#project-files.
4. For a step no sentence matches, read the vocabulary again and copy the right sentence ([writing scenarios](writing-scenarios.md)).
5. Validate again until it reports no problem.

## Run (only when the user asks)

1. State the project, the scenarios, the parameter values and the concurrency, and wait for the user's yes.
2. MCP: `start_execution`. CLI: `sauron run -p <project> --name <name>`, or `-d <path>` for a folder (https://raitonbl.github.io/sauron/reference/commands/#sauron-run); a token comes from the user's configuration or environment, never from you.
3. When the run refuses to start, read its message and go back to Validate.

## Follow an execution

MCP:

1. `wait_execution` with the execution's id, again until the execution ends. How waiting works: https://raitonbl.github.io/sauron/concepts/ai-agents/#waiting.
2. `list_scenarios` and `read_scenario_log` for the scenarios' outcome (https://raitonbl.github.io/sauron/concepts/ai-agents/#the-tools).
3. To stop it, ask the user, then `cancel_execution`.

CLI: read the command's output (https://raitonbl.github.io/sauron/reference/commands/#sauron-run). Its exit status: https://raitonbl.github.io/sauron/reference/commands/#exit-status. The report: https://raitonbl.github.io/sauron/reference/report-directory/.

## Debug a failed scenario

1. Read the scenario's error and log (MCP), or its folder in the report directory (CLI).
2. Tell the user which step failed and what the log says. A failed pipeline under test is a finding for the user, not a reason to change the scenario.
3. Change a scenario only when the scenario is wrong, then validate again before any new run.
4. A run that cannot reach the Git host or the engine is a configuration or permission matter: https://raitonbl.github.io/sauron/reference/permissions/.
