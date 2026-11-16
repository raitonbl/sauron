# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project status

`hecate` has no source code yet. The repository contains only a `.gitignore` and an Apache 2.0 `LICENSE`, and `main` has no commits.

- The `.gitignore` targets GoLand/IntelliJ, VS Code, macOS, Linux and Windows. That suggests a Go project, but no `go.mod` exists yet, so don't assume a module path, Go version or layout. Ask the user.
- There are no build, lint or test commands yet. Once tooling is added (`go.mod`, `Makefile`, CI config, etc.), update this file with the real commands, including how to run a single test.
- Shared IDE settings are deliberately kept in version control: `.idea/codeStyles`, `.idea/runConfigurations` and `.vscode/{settings,tasks,launch,extensions}.json` are un-ignored. Everything else under `.idea/` and `.vscode/` is ignored.

## Conventions

The user's skills and agents under `~/.claude/` apply here. This is a personal project, so the `personal`-scoped skills apply once they exist (for Go, `golang-personal-*`), along with the unqualified base skills. A project-level `.claude/` would override them.
