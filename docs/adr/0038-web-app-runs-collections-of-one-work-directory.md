# ADR-0038: The web app runs only the collections of one work directory, chosen by name

Status: Proposed · Date: 2026-11-30 · Importance: normal

## Context

- The web app's new-execution page asked for a collection's path, typed by hand. A browser never gives a page a folder's full path, so the page had no way to offer a picker for it.
- The server already reads the disk on the user's behalf, so it can list what a picker would show.
- The command line takes any path, a feature file or a collection, and the users who run it are not served by a picker.

## Decision

- **One work directory.** A configuration key names the folder the web app runs collections from. Empty, it is the `collections` folder of Sauron's home. A leading `~` is expanded, and the path must then be absolute, or the configuration fails to load.
- **The web app makes it when it starts,** with its parents, and does not start when it cannot. No other command makes or reads it.
- **A collection is a directory directly inside it,** named after the directory. Hidden directories, files and symbolic links are not listed, and nothing deeper is, though a request may still name a hidden directory or a symbolic link that stays inside.
- **The API lists the collections, and a request to validate or create an execution names one,** never a path. The server resolves the name inside the work directory, with a root that no path separator, `..` or symbolic link can leave, and refuses the request when the name is not a directory there or when a feature file of it leads outside.
- **An execution keeps its absolute path** and gains its collection's name.
- **The report directory stays a free path,** and the command line keeps taking any path.

[Web app](https://raitonbl.github.io/sauron/concepts/web-app/#work-directory) and [Configuration](https://raitonbl.github.io/sauron/reference/configuration/#web) state the outcome.

## Alternatives considered

**A browser-native folder picker:** a browser never exposes a folder's full path to a page, only the names and the contents of the files the user picks, so the server would have no path to run.

**A picker of recent paths,** built from the executions the server holds: it offers only paths already used, so a first collection still has to be typed, and the list empties when executions are removed or Sauron restarts. One folder that collections are put in gives a list that is always complete.

**A folder browser served by the server,** navigating the disk one folder at a time: a picker on the server is not needed when the collections sit in one folder, and a browser of any folder would let the page explore everything the user can read.

**Confining the report directory to the work directory too:** reports are written, not run, so they stay a free path wherever the user wants them; only what the web app reads and runs is confined.

## Consequences

- A collection outside the work directory cannot run from the web app; it is moved into the folder first, or run with `sauron run`.
- The web app can read and run only what lies under one folder, which the resolution inside its root enforces, with the server's tests on separators, `.`, `..` and symbolic links that lead outside, a collection's or one of its feature files'.
- Requests that sent a path no longer validate: the API changed in place, with no other client and no release.
- Published: [Web app](https://raitonbl.github.io/sauron/concepts/web-app/#work-directory), [Configuration](https://raitonbl.github.io/sauron/reference/configuration/#web).
