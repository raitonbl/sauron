# MCP tools

What each tool does, its inputs and its limits: https://raitonbl.github.io/sauron/concepts/ai-agents/#the-tools. How to connect them: https://raitonbl.github.io/sauron/tasks/connect-an-mcp-client/. This file maps the workflow's steps to tools and to their CLI counterparts.

| Step | MCP tool | CLI only |
|---|---|---|
| Check the connection, find the home | `get_info` | `sauron version`; the home: https://raitonbl.github.io/sauron/reference/configuration/#home |
| Read the vocabulary | `get_vocabulary` | `sauron show vocabulary` |
| See the plugins | `list_plugins` | the user's configuration |
| Find a project | `list_projects`, `get_project` | the folder the user names |
| Read a project's file | `read_project_file` | read the file |
| Read parameters | `list_project_parameters` | read the index and the values file |
| Read presets | `list_project_presets` | read the preset files |
| Write presets | `create_project_preset`, `update_project_preset`, `remove_project_preset` | write the preset file |
| Add a Git project | `add_project` | none: `sauron run --type git` (https://raitonbl.github.io/sauron/reference/commands/#sauron-run) |
| Refresh or switch a Git project | `fetch_project`, `update_project` | none |
| Remove a project | `remove_project` | none |
| Validate | `validate` | `sauron validate` |
| Run | `start_execution` | `sauron run` |
| Follow a run | `wait_execution`, `get_execution`, `list_executions` | the command's output |
| Read results | `list_features`, `list_scenarios`, `read_scenario_log` | the report directory |
| Stop or delete a run | `cancel_execution`, `delete_execution` | a signal: https://raitonbl.github.io/sauron/reference/commands/#signals |

Ask the user before `start_execution` and before every tool that acts at once: `remove_project`, `remove_project_preset`, `delete_execution`, `cancel_execution`, `fetch_project`, `update_project`.

When a tool returns an error, fix its cause before calling it again.
