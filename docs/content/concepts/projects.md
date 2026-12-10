+++
title = "Projects"
description = "What the web app keeps as a project: a local folder or a Git clone in Sauron's home, the files that describe it, how it is added and removed, and where its executions are kept."
weight = 60

[extra]
kind = "concept"
audience = ["operator"]
+++

A project is the folder of feature files that [Units of test](@/concepts/units-of-test.md#units-of-test) defines. `sauron run` takes any path or Git URI ([Commands](@/reference/commands.md)); the web app runs only the projects it keeps in Sauron's home, and this page says what it keeps and how.

## Where projects live {#where-projects-live}

Sauron's home is [`SAURON_HOME`](@/reference/configuration.md#home), `~/.sauron` unless set. A project is a folder directly inside `<home>/projects/`, and its name is the folder's name. A hidden folder (named `.…`) is not a project.

The executions of a project live beside it, in `<home>/executions/<project>/<execution-id>/`: each execution's record, its [report directory](@/reference/report-directory.md) and, for a Git project, its worktree. How many are kept, and for how long, is in [Executions kept](@/concepts/web-app.md#executions-kept).

## Local and Git projects {#local-and-git}

- **A local project** is a folder of `<home>/projects/` that holds an index file. The list finds it by itself, and nothing registers it, so the date its settings show as found is when its folder was last changed.
- **A Git project** is a clone that you add from a Git repository: its URI, a ref (a branch, a tag or a commit, `main` by default) and the folder of the repository that holds the project, which you pick in a tree of the fetched repository. Its feature files are the ones directly in that folder and one folder down, as [Units of test](@/concepts/units-of-test.md) says.
- **A folder with `.git` and no mark of Sauron's** is a local project: it is never fetched or reset.

## What describes a project {#what-describes-a-project}

A project describes itself in an index file and a values file. The index holds its name, description, tags, parameters and custom types; the values file holds the non-secret values that prefill a new execution. The values can be changed on the [Parameters tab](@/concepts/web-app.md#projects); a Git project keeps those values with Sauron's mark of the clone, over its repository's values file. [The project's files](@/reference/configuration.md#project-files) gives both and says which a command needs. Its [preset files](@/reference/configuration.md#preset-files) are changed on the [Presets tab](@/concepts/web-app.md#projects): a Git project's are written in the clone, never committed, and a fetch discards them.

## Adding a project {#adding-a-project}

- **A local project** is added by putting its folder, with its index file, in `<home>/projects/`. A project outside the home cannot run from the web app: move it there, or run it with `sauron run`.
- **A Git project** is added from the web app. Fetching the repository lists its folders: one that holds an index file comes with the names of its index and values files and with how many feature files, scenarios, parameters and custom types it has. The name, description and tags are filled in from the folder's index and may be changed; the name is fixed once added, and a name already taken is refused.
- **When git fails,** the refusal says which of five causes it was: the repository refused the machine's credentials, no repository is at the URI, its host could not be reached or did not answer in time, the repository has no such branch, tag or commit, or anything else, with git's own message.
- **Sauron clones and fetches with the git installed on the machine,** so the machine's credential helpers and SSH configuration apply and Sauron holds no credential. Any URI git accepts is passed to it as given ([Threat model](@/concepts/threat-model.md)), apart from what the web app, the AI tools and `sauron run` all refuse: a URI or a ref that starts with `-`, holds whitespace or a control character, or is longer than 2048 (a URI) or 255 (a ref) characters; an `http` or `https` URI with a user name or password in it; and a sub-path that holds `\` or an empty, `.` or `..` segment. Those credentials need read access only: [Permissions](@/reference/permissions.md#project-clones).
- **The ref** of a Git project is a property of the project, edited on its settings page; the URI and the folder cannot be. The project's executions are kept, and an execution cannot use another ref.

## Removing a project {#removing-a-project}

- **A project is removed** from its page, after you type its name to confirm. It is refused while an execution of the project runs. Removing deletes the project's executions, then its folder; for a local project that deletes your files in `<home>/projects/`, and the confirmation says so.
- **A folder that vanishes** takes its history with it: when the web app starts, the executions of a project with no folder and no running execution are deleted, and logged.
- **One web app per home** is assumed, and nothing guards against a second.

## What's next

- [Web app](@/concepts/web-app.md#projects): what the pages show of a project, and what they read of it.
- [The project's files](@/reference/configuration.md#project-files): the index file and the values file.
- [Run a project](@/tasks/run-a-project.md): run its feature files from the command line.
