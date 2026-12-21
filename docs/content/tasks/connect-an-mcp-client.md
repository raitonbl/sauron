+++
title = "Connect an MCP client"
description = "Connect an AI agent to Sauron's tools: over HTTP while the web app runs, or through sauron mcp, in Claude Code, GitHub Copilot, Copilot CLI and the clients that share the mcpServers shape."
weight = 50

[extra]
kind = "task"
audience = ["operator"]
+++


An AI agent connected to Sauron lists your projects, writes feature files, starts executions and waits for them, through the tools [AI agents](@/concepts/ai-agents.md) lists. You connect it once, in the agent's own settings.

## Before you begin

- `sauron` installed, and its configuration in Sauron's home as `configuration.yaml` or `configuration.json` ([home](@/reference/configuration.md#home)). The agent then starts Sauron with no `--config`, and no token goes into the agent's settings.
- For HTTP, `sauron serve` running. The examples use port 7878; use the port the web app prints.

## Choose HTTP or standard input and output

1. Use HTTP, at `http://127.0.0.1:7878/mcp`, while the web app runs: the agent sees the web app's projects and executions.
2. Otherwise use `sauron mcp`, which the agent starts itself. It refuses to start while a Sauron server answers on the port; see [Where an agent reaches the tools](@/concepts/ai-agents.md#where).

## Claude Code

1. Add Sauron over HTTP:

   ```sh
   claude mcp add --transport http sauron http://127.0.0.1:7878/mcp
   ```

   Or over standard input and output:

   ```sh
   claude mcp add --transport stdio sauron -- sauron mcp
   ```

2. To share it with a repository, write its `.mcp.json` instead. An entry with no `type` is a command; a `url` needs `"type": "http"`.

   ```json
   {"mcpServers": {"sauron": {"type": "http", "url": "http://127.0.0.1:7878/mcp"}}}
   ```

   ```json
   {"mcpServers": {"sauron": {"command": "sauron", "args": ["mcp"]}}}
   ```

## GitHub Copilot in VS Code

1. Add Sauron to `~/.copilot/mcp-config.json`, or `$COPILOT_HOME/mcp-config.json` when `COPILOT_HOME` is set, under the top-level `mcpServers`:

   ```json
   {"mcpServers": {"sauron": {"type": "http", "url": "http://127.0.0.1:7878/mcp", "tools": ["*"]}}}
   ```

   ```json
   {"mcpServers": {"sauron": {"type": "stdio", "command": "sauron", "args": ["mcp"], "tools": ["*"]}}}
   ```

2. To share it with a workspace, write the same entry in `.mcp.json` at the workspace's root; VS Code reads that file only when the setting `chat.mcp.workspaceRootConfig.enabled` is on. Do not use `.vscode/mcp.json`: its format belongs to a harness VS Code deprecates.

## GitHub Copilot CLI

1. Add Sauron over HTTP:

   ```sh
   copilot mcp add --transport http sauron http://127.0.0.1:7878/mcp
   ```

   Or over standard input and output:

   ```sh
   copilot mcp add sauron -- sauron mcp
   ```

   Both write `~/.copilot/mcp-config.json`, which Copilot in VS Code reads too.

## Clients that share the mcpServers shape

1. **Claude Desktop**, over standard input and output only: add the entry below to `claude_desktop_config.json`, at the path for your system given in [Connect to local MCP servers](https://modelcontextprotocol.io/docs/develop/connect-local-servers), then restart it.

   ```json
   {"mcpServers": {"sauron": {"command": "sauron", "args": ["mcp"]}}}
   ```

2. **Cursor**: add an entry to `~/.cursor/mcp.json`, or to `.cursor/mcp.json` in a project. Over standard input and output it is the entry above; over HTTP it is:

   ```json
   {"mcpServers": {"sauron": {"url": "http://127.0.0.1:7878/mcp"}}}
   ```

## Check the connection

1. Ask the agent to call `get_info`. It answers with Sauron's version and home.
2. A 403 means the URL's host or port differs from the web app's: use `127.0.0.1` or `localhost` and the port the web app prints. With the right host and port, it means the client sends an `Origin` of its own, as a page in a browser does: use `sauron mcp` instead.
3. When `sauron mcp` refuses to start, its message names the address of the running server: connect over HTTP to that address instead.

## What's next

- [AI agents](@/concepts/ai-agents.md)
- [Web app](@/concepts/web-app.md)
- [Run a project](@/tasks/run-a-project.md)
