# ADR-0038: The web app runs only the collections of one work directory, chosen by name

Status: Accepted · Date: 2026-11-30 · Importance: normal

## Context

- The web app's new-execution page asked for a collection's path, typed by hand. A browser never gives a page a folder's full path, so the page had no way to offer a picker for it.
- The server already reads the disk on the user's behalf, so it can list what a picker would show.
- The command line takes any path, a feature file or a collection, and the users who run it are not served by a picker.

## Decision

- **One work directory.** A configuration key names the folder the web app runs collections from. Empty, it is the `collections` folder of Sauron's home. A leading `~` is expanded, and the path must then be absolute, or the configuration fails to load.
- **The web app makes it when it starts,** with its parents, and does not start when it cannot. No other command makes or reads it.
- **A collection is a directory directly inside it,** named after the directory. Hidden directories, files and symbolic links are not listed, and nothing deeper is, though a request may still name a hidden directory or a symbolic link that stays inside.
- **The API lists the collections, and a request to validate or create an execution names one,** never a path. The server resolves the name inside the work directory, with a root that no path separator, `..` or symbolic link can leave, and refuses the request when the name is not a directory there.
- **Every read of a collection goes through that root,** at any depth and for the execution's whole life: the validation lists and reads the collection through it, and the execution opens the work directory as its root when it starts, closes it when it ends, and reads the collection only through it. A symbolic link anywhere in the collection that leads outside cannot be read, even one swapped in after the request was checked: a validation reports that file, and an execution fails before any scenario runs.
- **An execution keeps its absolute path** and gains its collection's name.
- **The server chooses an execution's report directory.** A request never names one: when the server creates the execution, once the request is accepted, it makes a folder of its own in the system's temporary folder, readable by the user only, and deleting the execution deletes that folder. The command line keeps taking any path for the report, or makes such a folder when it is given none.

[Web app](https://raitonbl.github.io/sauron/concepts/web-app/#work-directory) and [Configuration](https://raitonbl.github.io/sauron/reference/configuration/#web) state the outcome.

## Alternatives considered

**A browser-native folder picker:** a browser never exposes a folder's full path to a page, only the names and the contents of the files the user picks, so the server would have no path to run.

**A picker of recent paths,** built from the executions the server holds: it offers only paths already used, so a first collection still has to be typed, and the list empties when executions are removed or Sauron restarts. One folder that collections are put in gives a list that is always complete.

**A folder browser served by the server,** navigating the disk one folder at a time: a picker on the server is not needed when the collections sit in one folder, and a browser of any folder would let the page explore everything the user can read.

**A report directory the request names, free or confined to the work directory:** the page would ask for a path a browser cannot pick, a typed path could clash with another execution's or hold old files, and the server could never safely delete a folder it did not make. A folder the server makes is always empty, unique and its own to delete.

## Consequences

- A collection outside the work directory cannot run from the web app; it is moved into the folder first, or run with `sauron run`.
- The web app can read and run only what lies under one folder, which reading through its root enforces at every depth, with the server's tests on separators, `.`, `..`, symbolic links that lead outside (a collection's, a feature file's, and one reached through a nested symbolic link) and symbolic links that stay inside, which work.
- A feature file that leads outside is no longer refused up front as part of resolving the name: the read that would follow it fails instead, so it is reported where the file is read.
- Requests that sent a path no longer validate: the API changed in place, with no other client and no release. Neither does a request that names a report directory.
- A report of the web app lasts as long as its execution: deleting the execution deletes the report, and a report outlives a restart of the server only as a folder nothing lists.
- Published: [Web app](https://raitonbl.github.io/sauron/concepts/web-app/#work-directory), [Configuration](https://raitonbl.github.io/sauron/reference/configuration/#web).
