+++
title = "Functional requirements"
description = "The functional requirements: what Sauron does for you, each stated as one sentence with its acceptance criteria."
weight = 10

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer", "plugin-author"]

[[extra.records]]
id = "REQ-F-001"
area = "language"
priority = "must"

[[extra.records.criteria]]
id = "REQ-F-001.1"
given = "a step that no sentence matches"
when = "`sauron run` ends"
then = "the scenario's status is `Undefined`, its error says the step is not implemented and the command fails"

[[extra.records.criteria]]
id = "REQ-F-001.2"
given = "a step that writes a status Sauron does not know"
when = "the step runs"
then = "it fails before it acts, naming `{status}` and the unknown status"

[[extra.records.criteria]]
id = "REQ-F-001.3"
given = "`--parameter base=https://example.test`"
when = "a step reads `.Parameters.base`"
then = "it gets that URL"

[[extra.records.criteria]]
id = "REQ-F-001.4"
given = "a step that reads a parameter or a value the scenario does not have"
when = "the step runs"
then = "it fails naming the missing value"

[[extra.records]]
id = "REQ-F-002"
area = "repository"
priority = "must"

[[extra.records.criteria]]
id = "REQ-F-002.1"
given = "`the project \"platform/payments-api\"`, a new branch and a staged file"
when = "`a commit is pushed` runs"
then = "the scenario's one commit of everything staged is pushed to that branch, which is created first"

[[extra.records.criteria]]
id = "REQ-F-002.2"
given = "a branch the scenario works on"
when = "`a merge request is opened into \"main\"` runs"
then = "a merge request (a pull request on GitHub) from that branch into `main` is open, any staged change committed first"

[[extra.records.criteria]]
id = "REQ-F-002.3"
given = "`the maven project version is staged as \"1.4.0\"`"
when = "the commit is pushed"
then = "the root `pom.xml` holds that version and the rest of the file is unchanged; the same for npm, go and the go toolchain"

[[extra.records.criteria]]
id = "REQ-F-002.4"
given = "a step that pushed a commit"
when = "a later step reads `.Git.Branch` or `.Git.Commit.SHA`"
then = "it gets the branch and the commit the repository produced"

[[extra.records]]
id = "REQ-F-003"
area = "workflow"
priority = "must"

[[extra.records.criteria]]
id = "REQ-F-003.1"
given = "a commit the scenario pushed and the repository's own CI as the engine"
when = "`a workflow should be triggered` runs"
then = "it passes once the engine has started a workflow on that Git event"

[[extra.records.criteria]]
id = "REQ-F-003.2"
given = "a branch"
when = "`the workflow is started on the branch with the variables:` runs"
then = "the workflow starts on that branch and each row is passed as an input on GitHub, a pipeline variable on GitLab, a template parameter on Argo"

[[extra.records.criteria]]
id = "REQ-F-003.3"
given = "a workflow run"
when = "`the workflow status should be SUCCEEDED` runs"
then = "it waits until the run has that status, and fails at once when the run ends with another"

[[extra.records.criteria]]
id = "REQ-F-003.4"
given = "a workflow run"
when = "`the jobs should be:` runs with a table"
then = "it waits until every job of the table exists and matches each filled cell (`runs after`, `start`, `status`), other jobs allowed, and fails at once when a row can no longer hold"

[[extra.records.criteria]]
id = "REQ-F-003.5"
given = "a job that still runs"
when = "`job \"unit-test\" log should not match \"panic:\"` runs"
then = "it waits for the job to finish and holds if its log does not match"

[[extra.records.criteria]]
id = "REQ-F-003.6"
given = "a GitLab job with artifacts"
when = "`job \"build\" artifact \"dist/app.zip\" is downloaded as \"app\"` runs"
then = "it waits until the job has finished and the file at that path becomes the scenario file `app`"

[[extra.records]]
id = "REQ-F-004"
area = "engines"
priority = "must"

[[extra.records.criteria]]
id = "REQ-F-004.1"
given = "the engines `gitlab-ci` (the default) and `argo`"
when = "you run with `--engine argo`"
then = "the scenarios run on Argo"

[[extra.records.criteria]]
id = "REQ-F-004.2"
given = "the vocabulary of any engine"
when = "you read its `status` type"
then = "it lists the same seven statuses: `PENDING`, `RUNNING`, `WAITING`, `SUCCEEDED`, `FAILED`, `CANCELED`, `SKIPPED`"

[[extra.records.criteria]]
id = "REQ-F-004.3"
given = "the Argo engine"
when = "the step `a workflow should be triggered` runs"
then = "it fails"

[[extra.records.criteria]]
id = "REQ-F-004.4"
given = "a sentence its engine does not support (a job artifact on GitHub, a workflow artifact on GitLab, an artifact download or `CANCELED` on Argo)"
when = "the step runs"
then = "it fails"

[[extra.records]]
id = "REQ-F-005"
area = "artifacts"
priority = "must"

[[extra.records.criteria]]
id = "REQ-F-005.1"
given = "a server holding `app.zip` and its `SHA256SUMS`"
when = "a scenario downloads the file and checks it against the checksum file"
then = "the steps pass"

[[extra.records.criteria]]
id = "REQ-F-005.2"
given = "a checksum file that does not match the archive"
when = "the check runs"
then = "the step fails with the error that the archive has another sha256 checksum"

[[extra.records.criteria]]
id = "REQ-F-005.3"
given = "a downloaded archive"
when = "steps assert its entries (`should contain`, `should not contain`, `should contain exactly`, an entry `should match`)"
then = "each holds or fails on the archive's real entries"

[[extra.records.criteria]]
id = "REQ-F-005.4"
given = "`archive \"app\" entry \"VERSION\" is saved as \"version\"`"
when = "a later step reads `.Values.version`"
then = "it gets the entry's content"

[[extra.records.criteria]]
id = "REQ-F-005.5"
given = "a package that the registry has only after a few probes"
when = "`should exist` runs within its `pull_wait`"
then = "it passes once the package is there"

[[extra.records.criteria]]
id = "REQ-F-005.6"
given = "a host with no container daemon"
when = "`the image \"registry.example.com/payments-api:1.4.0\" should exist` runs"
then = "only the registry is asked for the manifest, with no daemon and no layers"

[[extra.records.criteria]]
id = "REQ-F-005.7"
given = "two steps of a scenario that download the same URL with the same headers, neither with `again`"
when = "the scenario runs"
then = "the server serves it once"

[[extra.records.criteria]]
id = "REQ-F-005.8"
given = "a file larger than `http.download.max_size`, which is 1GiB unless configured"
when = "`the file \"https://downloads.example.com/app/1.4.0/app-linux-amd64.zip\" is downloaded as \"app\"` runs"
then = "the step fails, saying the download is over the size limit, and the download is not retried"

[[extra.records]]
id = "REQ-F-006"
area = "programs"
priority = "should"

[[extra.records.criteria]]
id = "REQ-F-006.1"
given = "a script that exits with 3"
when = "the scenario runs it and then checks the exit code 3"
then = "both steps pass"

[[extra.records.criteria]]
id = "REQ-F-006.2"
given = "a script the scenario downloaded as `cli`"
when = "the step `file \"cli\" is run` runs it"
then = "it runs in a new folder with stdin closed"

[[extra.records.criteria]]
id = "REQ-F-006.3"
given = "a scenario that started a container"
when = "it ends, passed or failed"
then = "the container is removed"

[[extra.records]]
id = "REQ-F-007"
area = "plugins"
priority = "should"

[[extra.records.criteria]]
id = "REQ-F-007.1"
given = "a plugin `deployer` with one sentence"
when = "you list the vocabulary"
then = "the sentence appears as `Then` with the source `deployer`"

[[extra.records.criteria]]
id = "REQ-F-007.2"
given = "a plugin sentence with a typed placeholder"
when = "a step matches it"
then = "the operation receives the value as that type, with the scenario's values and files, and its Git ref and workflow when recorded"

[[extra.records.criteria]]
id = "REQ-F-007.3"
given = "an operation that sets a value and a file"
when = "its step ends"
then = "a later step reads both"

[[extra.records.criteria]]
id = "REQ-F-007.4"
given = "`auth.tokn`, a key the schema does not declare"
when = "`sauron validate` starts"
then = "it fails with `plugin \"vault\": settings: auth.tokn: unknown attribute`"

[[extra.records.criteria]]
id = "REQ-F-007.5"
given = "`SAURON_PLUGIN_VAULT_AUTH_TOKEN`"
when = "`sauron run` starts"
then = "the plugin `vault` receives its value as `auth.token`"

[[extra.records.criteria]]
id = "REQ-F-007.6"
given = "a plugin that refuses a setting its schema allows"
when = "`sauron run` starts"
then = "it fails with the plugin's diagnostic, naming the plugin, before any scenario runs"

[[extra.records]]
id = "REQ-F-008"
area = "run"
priority = "must"

[[extra.records.criteria]]
id = "REQ-F-008.1"
given = "a feature file whose scenario passes"
when = "`sauron run` ends"
then = "it exits zero"

[[extra.records.criteria]]
id = "REQ-F-008.2"
given = "a feature file whose scenario fails"
when = "`sauron run` ends"
then = "it exits non-zero"

[[extra.records.criteria]]
id = "REQ-F-008.3"
given = "a project of two feature files"
when = "you run `sauron run` on it"
then = "the scenarios of both files run"

[[extra.records.criteria]]
id = "REQ-F-008.4"
given = "a run in which a scenario failed"
when = "it ends"
then = "the output holds the totals line with the passed and failed counts and `Report: <report-dir>`"

[[extra.records.criteria]]
id = "REQ-F-008.5"
given = "the variable `CI` is set"
when = "`sauron run` runs"
then = "the error output holds one line per finished scenario and nothing is redrawn"

[[extra.records.criteria]]
id = "REQ-F-008.6"
given = "a run in a terminal"
when = "it ends"
then = "its summary on the output holds no colour codes"

[[extra.records]]
id = "REQ-F-009"
area = "concurrency"
priority = "should"

[[extra.records.criteria]]
id = "REQ-F-009.1"
given = "`--concurrency 2` and three scenarios in no group"
when = "the run starts"
then = "at most two scenarios run at once"

[[extra.records.criteria]]
id = "REQ-F-009.2"
given = "two scenarios of the group `release` in two feature files"
when = "the run starts"
then = "the one written first finishes before the other starts"

[[extra.records.criteria]]
id = "REQ-F-009.3"
given = "a scenario tagged with two different groups"
when = "`sauron run` starts"
then = "it fails and no scenario runs"

[[extra.records]]
id = "REQ-F-010"
area = "cleanup"
priority = "must"

[[extra.records.criteria]]
id = "REQ-F-010.1"
given = "a scenario that created a branch and started a pipeline that still runs"
when = "the scenario fails"
then = "the branch is deleted and the pipeline is cancelled"

[[extra.records.criteria]]
id = "REQ-F-010.2"
given = "a commit the scenario pushed to a branch that already existed"
when = "the scenario ends"
then = "the commit is not undone"

[[extra.records.criteria]]
id = "REQ-F-010.3"
given = "`execution.post_execution_cleanup.enabled` is true and a scenario that opened a merge request"
when = "the scenario ends"
then = "the merge request is closed"

[[extra.records.criteria]]
id = "REQ-F-010.4"
given = "a scenario that downloaded a file"
when = "it ends"
then = "its folder and the file are gone"

[[extra.records.criteria]]
id = "REQ-F-010.5"
given = "a scenario whose workflow run never finishes"
when = "the scenario's timeout passes"
then = "the scenario ends as timed out and its cleanup runs"

[[extra.records]]
id = "REQ-F-011"
area = "validate"
priority = "should"

[[extra.records.criteria]]
id = "REQ-F-011.1"
given = "a project or a feature file whose files all parse"
when = "you run `sauron validate` on it"
then = "it prints `OK` and exits zero"

[[extra.records.criteria]]
id = "REQ-F-011.2"
given = "a feature file that does not parse"
when = "you run `sauron validate` on it"
then = "it prints `INVALID` and one line with its path, the line and the problem, and exits non-zero"

[[extra.records.criteria]]
id = "REQ-F-011.3"
given = "a configuration whose repository has no token"
when = "you run `sauron validate`"
then = "it checks the files"

[[extra.records.criteria]]
id = "REQ-F-011.4"
given = "the default engine is Argo"
when = "you validate a scenario with the step `a workflow should be triggered`"
then = "that step is reported"

[[extra.records.criteria]]
id = "REQ-F-011.5"
given = "a custom type `environment` with the pattern `^[a-z]+$` and a step that writes `\"Prod\"` for it"
when = "you validate"
then = "it reports `{environment} \"Prod\": does not match ^[a-z]+$`"

[[extra.records.criteria]]
id = "REQ-F-011.6"
given = "a project and a feature file"
when = "you run `sauron validate` with both paths"
then = "it exits non-zero, refusing the second path"

[[extra.records]]
id = "REQ-F-012"
area = "vocabulary"
priority = "should"

[[extra.records.criteria]]
id = "REQ-F-012.1"
given = "Sauron's own sentences"
when = "the vocabulary is generated"
then = "every one of them is listed with its example"

[[extra.records.criteria]]
id = "REQ-F-012.2"
given = "an Argo engine"
when = "you run `sauron show vocabulary`"
then = "the Git-only sentences are not listed"

[[extra.records.criteria]]
id = "REQ-F-012.3"
given = "a configuration whose repository has no token"
when = "you run `sauron show vocabulary`"
then = "it lists the vocabulary"

[[extra.records.criteria]]
id = "REQ-F-012.4"
given = "`sauron export vocabulary --format yaml` and a path"
when = "the command ends"
then = "the file holds the vocabulary document"

[[extra.records.criteria]]
id = "REQ-F-012.5"
given = "the web app's vocabulary page"
when = "it is opened"
then = "it requests nothing from another host"

[[extra.records.criteria]]
id = "REQ-F-012.6"
given = "`sauron serve`"
when = "it starts"
then = "it prints the web app's URL and serves the vocabulary page there until Ctrl-C"

[[extra.records.criteria]]
id = "REQ-F-012.7"
given = "GitHub's own CI"
when = "you run `sauron show vocabulary`"
then = "`the workflow is started on the merge request` is not listed"

[[extra.records]]
id = "REQ-F-013"
area = "configuration"
priority = "must"

[[extra.records.criteria]]
id = "REQ-F-013.1"
given = "a file with `execution.scenario_timeout: 45m` and `SAURON_EXECUTION_SCENARIO_TIMEOUT=1h`"
when = "a command loads the configuration"
then = "the timeout is one hour"

[[extra.records.criteria]]
id = "REQ-F-013.2"
given = "`SAURON_EXECUTION_SCENARIO_TIMEOUT=1h` and `--set execution.scenario_timeout=2h`"
when = "a command loads the configuration"
then = "the timeout is two hours"

[[extra.records.criteria]]
id = "REQ-F-013.3"
given = "`scenario_timeout: 3` under `execution` in the file"
when = "a command loads it"
then = "it fails naming `execution.scenario_timeout` and the expected type"

[[extra.records.criteria]]
id = "REQ-F-013.4"
given = "`--set execution.timeout=1m`"
when = "a command loads the configuration"
then = "it fails naming the unknown key `execution.timeout`"

[[extra.records.criteria]]
id = "REQ-F-013.5"
given = "a configuration whose repository has no token"
when = "`sauron run` starts"
then = "it fails with an error naming the three ways to set the token"

[[extra.records.criteria]]
id = "REQ-F-013.6"
given = "`configuration.yaml` with `execution.scenario_timeout: 45m` in `SAURON_HOME` and no `--config`"
when = "a command loads the configuration"
then = "the timeout is 45 minutes"

[[extra.records.criteria]]
id = "REQ-F-013.7"
given = "both `configuration.yaml` and `configuration.json` in `SAURON_HOME`"
when = "a command loads the configuration"
then = "only `configuration.yaml` is read"

[[extra.records.criteria]]
id = "REQ-F-013.8"
given = "a `configuration.yaml` in `SAURON_HOME` and `--config other.yaml`"
when = "a command loads the configuration"
then = "only `other.yaml` is read"

[[extra.records]]
id = "REQ-F-014"
area = "report"
priority = "should"

[[extra.records.criteria]]
id = "REQ-F-014.1"
given = "a run that finished with one failed scenario"
when = "a script reads the run's `overview.yaml`"
then = "its kind is `ExecutionReport`, its status `finished` and its verdict `failed`"

[[extra.records.criteria]]
id = "REQ-F-014.2"
given = "a feature file or a project"
when = "`sauron run` writes its report"
then = "each scenario has one folder, `<report-dir>/[<project>/]<feature>/<scenario>`, with its `scenario.yaml` and its `bdd.txt`"

[[extra.records.criteria]]
id = "REQ-F-014.3"
given = "a scenario that ran"
when = "you open its `bdd.txt`"
then = "it holds the scenario's title and each step with its keyword as written"

[[extra.records.criteria]]
id = "REQ-F-014.4"
given = "a report directory that holds a file or a folder"
when = "`sauron run` starts"
then = "it fails before any scenario runs"

[[extra.records.criteria]]
id = "REQ-F-014.5"
given = "a report directory that does not exist"
when = "`sauron run` starts"
then = "the folder and its parents are made"

[[extra.records.criteria]]
id = "REQ-F-014.6"
given = "a run that is still going"
when = "you read its `overview.yaml`"
then = "its status is `running` and the scenarios finished so far are there"

[[extra.records.criteria]]
id = "REQ-F-014.7"
given = "a project with `a.feature` and `sub.feature` at its root and `sub/a.feature` one folder down"
when = "`sauron run` writes its report"
then = "the scenarios of `sub/a.feature` are in `<report-dir>/<project>/sub/a.feature/<scenario>`, apart from those of `a.feature` and `sub.feature`, which keep `<project>/a/` and `<project>/sub/`"

[[extra.records]]
id = "REQ-F-015"
area = "signals"
priority = "should"

[[extra.records.criteria]]
id = "REQ-F-015.1"
given = "a run with one scenario running and two waiting"
when = "you press Ctrl-C once"
then = "the two waiting scenarios are cancelled, the running step fails and its cleanup runs, and the command exits with status 3"

[[extra.records.criteria]]
id = "REQ-F-015.2"
given = "a cancelled run whose cleanup still runs"
when = "a second SIGINT arrives"
then = "the step programs still running are killed and the process exits with status 130"

[[extra.records.criteria]]
id = "REQ-F-015.3"
given = "a run"
when = "a SIGTERM arrives"
then = "the run is cancelled as by a first SIGINT"

[[extra.records]]
id = "REQ-F-016"
area = "traces"
priority = "could"

[[extra.records.criteria]]
id = "REQ-F-016.1"
given = "a scenario of three steps"
when = "the run ends"
then = "its trace holds a `scenario <name>` span with three `step <text>` spans under it, none nested in another"

[[extra.records.criteria]]
id = "REQ-F-016.2"
given = "a scenario that ran"
when = "you read its `scenario.yaml`"
then = "its trace id is in it"

[[extra.records.criteria]]
id = "REQ-F-016.3"
given = "a run of two scenarios"
when = "it ends"
then = "each scenario's folder holds the spans and the log lines of its own trace, and the root holds the others"

[[extra.records.criteria]]
id = "REQ-F-016.4"
given = "a plugin that records a span during a step"
when = "the run ends"
then = "the span is in the scenario's `traces.jsonl`, in the scenario's trace"

[[extra.records]]
id = "REQ-F-017"
area = "projects"
priority = "unset"

[[extra.records.criteria]]
id = "REQ-F-017.1"
given = "a folder with an index file directly in `<home>/projects/`"
when = "the web app lists the projects"
then = "the folder is listed as a local project, named as the folder is"

[[extra.records.criteria]]
id = "REQ-F-017.2"
given = "a Git URI, a ref and a folder of the repository"
when = "the project is added in the web app"
then = "it is cloned into `<home>/projects/` and listed with the feature files directly in that folder"

[[extra.records.criteria]]
id = "REQ-F-017.3"
given = "a project name that holds `/` or `\\`, or is `.` or `..`"
when = "a request names it"
then = "the request is refused with the reason `a project's name, not a path`"

[[extra.records.criteria]]
id = "REQ-F-017.4"
given = "a project with an execution that runs"
when = "you remove it"
then = "the removal is refused with `PROJECT_RUNNING` and the project stays"

[[extra.records.criteria]]
id = "REQ-F-017.5"
given = "a project with no execution that runs"
when = "you remove it"
then = "its executions and then its folder are deleted"

[[extra.records.criteria]]
id = "REQ-F-017.6"
given = "a project with `sub/b.feature` one folder down"
when = "it is validated or run, or its files are listed"
then = "the file is found as `sub/b.feature`, with `/` on every system, and is selected by `sub/b.feature` or `sub/b.feature:<name>`, never by `b.feature`"

[[extra.records.criteria]]
id = "REQ-F-017.7"
given = "a project with feature files two folders down, in a hidden folder or in a folder reached through a symbolic link"
when = "it is validated or run"
then = "those files are ignored and nothing reports them"

[[extra.records]]
id = "REQ-F-018"
area = "executions"
priority = "unset"

[[extra.records.criteria]]
id = "REQ-F-018.1"
given = "a project whose scenarios are all selected"
when = "you start an execution"
then = "the execution runs them and its page shows the outcome of each scenario once it ends"

[[extra.records.criteria]]
id = "REQ-F-018.2"
given = "an execution named `nightly` kept in the project"
when = "you start another execution named `nightly` in it"
then = "the start is refused with `EXECUTION_NAME_TAKEN`"

[[extra.records.criteria]]
id = "REQ-F-018.3"
given = "a parameter value that its type refuses"
when = "you start the execution"
then = "the request is refused, naming the parameter"

[[extra.records.criteria]]
id = "REQ-F-018.4"
given = "an execution that runs"
when = "you cancel it"
then = "the execution ends and its scenarios clean up"

[[extra.records.criteria]]
id = "REQ-F-018.5"
given = "an execution of a Git project opened on a commit"
when = "the project's ref moves on the Git host and is fetched again"
then = "the execution that runs keeps running at the commit it was opened on"

[[extra.records.criteria]]
id = "REQ-F-018.6"
given = "an execution that had not ended"
when = "Sauron stops and the web app starts again"
then = "the execution is `ERRORED` with the reason `interrupted: Sauron stopped` and is not resumed"

[[extra.records.criteria]]
id = "REQ-F-018.7"
given = "a finished execution of a project"
when = "you retry it in the web app and start the new execution with only the name proposed"
then = "the new execution runs at the project's current commit with the finished one's scenarios that still exist, its parameter values, maximum concurrency and description, and without its tags"

[[extra.records]]
id = "REQ-F-019"
area = "retention"
priority = "unset"

[[extra.records.criteria]]
id = "REQ-F-019.1"
given = "`web.execution_cache.number_of_records` of 2 and a project with three finished executions"
when = "an execution finishes"
then = "the oldest finished execution is removed and the two newest are kept"

[[extra.records.criteria]]
id = "REQ-F-019.2"
given = "`web.execution_cache.maximum_duration` of `1h` and an execution that finished two hours ago"
when = "the web app starts"
then = "the execution is removed with its report directory"

[[extra.records.criteria]]
id = "REQ-F-019.3"
given = "an execution that runs"
when = "the history is checked"
then = "the execution is kept, whatever its age or the number of finished ones"

[[extra.records.criteria]]
id = "REQ-F-019.4"
given = "a project that has no folder and no execution that runs"
when = "the web app starts"
then = "its executions are deleted"

[[extra.records.criteria]]
id = "REQ-F-019.5"
given = "`web.execution_cache.number_of_records` of 0"
when = "the web app starts"
then = "it fails with `config: invalid: web.execution_cache.number_of_records 0: must be at least 1`"

[[extra.records]]
id = "REQ-F-020"
area = "projects"
priority = "must"

[[extra.records.criteria]]
id = "REQ-F-020.1"
given = "a local project whose values file holds a comment and `environment: dev`"
when = "you set `environment` to `staging` on its Parameters tab"
then = "the values file holds `environment: staging` and keeps the comment, and a new execution is prefilled with `staging`"

[[extra.records.criteria]]
id = "REQ-F-020.2"
given = "a Git project whose repository's values file holds `environment: dev`"
when = "you set `environment` to `staging` and then fetch the project"
then = "the clone's values file is unchanged and a new execution is prefilled with `staging`"

[[extra.records.criteria]]
id = "REQ-F-020.3"
given = "a parameter of type integer and another the project's scenarios do not use"
when = "you save `abc` for the first and any value for the second"
then = "the save is refused, naming both parameters, and nothing is saved"

[[extra.records]]
id = "REQ-F-021"
area = "web-app"
priority = "unset"

[[extra.records.criteria]]
id = "REQ-F-021.1"
given = "`sauron serve` serving"
when = "an AI agent lists the tools at `/mcp`"
then = "the tools the AI agents page lists are listed"

[[extra.records.criteria]]
id = "REQ-F-021.2"
given = "a running execution"
when = "an AI agent calls `wait_execution` with a timeout"
then = "it returns the execution at its next state change, its end or the timeout, whichever comes first"

[[extra.records.criteria]]
id = "REQ-F-021.3"
given = "a Sauron server answering on the port"
when = "`sauron mcp` starts"
then = "it fails with `a Sauron server is running; connect your agent to http://127.0.0.1:<port>/mcp`"

[[extra.records.criteria]]
id = "REQ-F-021.4"
given = "no Sauron server answering on the port"
when = "an AI agent starts `sauron mcp`"
then = "the same tools are listed over its standard input and output"

[[extra.records]]
id = "REQ-F-022"
area = "projects"
priority = "unset"

[[extra.records.criteria]]
id = "REQ-F-022.1"
given = "a project with `staging.preset.yaml` setting `environment: staging`, a scenario tagged `@sauron_preset_staging` and one with no preset tag"
when = "you run the project"
then = "the tagged scenario reads `staging` and the other reads the project's value, in one run"

[[extra.records.criteria]]
id = "REQ-F-022.2"
given = "a Feature tagged `@sauron_preset_dev` and one of its scenarios tagged `@sauron_preset_staging`"
when = "you run it"
then = "that scenario reads the `staging` preset's values"

[[extra.records.criteria]]
id = "REQ-F-022.3"
given = "a scenario tagged `@sauron_preset_qa` and no `qa.preset.yaml` or `qa.preset.json` in the project"
when = "you run the project"
then = "the scenario runs and reads the project's values"

[[extra.records.criteria]]
id = "REQ-F-022.4"
given = "a scenario tagged `@sauron_preset_staging`, whose preset sets `environment: staging`"
when = "you run it with `--parameter environment=prod`"
then = "the scenario reads `prod`, and its `scenario.yaml` names the preset and the values it ran with"

[[extra.records.criteria]]
id = "REQ-F-022.5"
given = "a project in the web app"
when = "you create, edit, rename or remove a preset on its Presets tab, or with the AI tools"
then = "its `<name>.preset.yaml` file is written, renamed or deleted, in a Git project's clone too, and a name that is invalid or that another preset has is refused"

[[extra.records.criteria]]
id = "REQ-F-022.6"
given = "a Git project whose preset files were changed in the web app"
when = "the web app is about to fetch it"
then = "it asks first, and the fetch discards those changes"

[[extra.records.criteria]]
id = "REQ-F-022.7"
given = "a preset that sets `repository_url: \"{{ .HTTP.Servers.nexus.URL }}/repo\"` and a configuration whose `http.servers.nexus.url` is `https://nexus.example`"
when = "you run a scenario tagged with it"
then = "the scenario reads `https://nexus.example/repo`, checked against the parameter's type, and the execution's history keeps that value"

[[extra.records.criteria]]
id = "REQ-F-022.8"
given = "a preset that sets a parameter to `{{ .Git.Branch }}`"
when = "you validate the project"
then = "it is `INVALID`, with an `INVALID-PRESET` problem of the preset file naming the parameter and `.Git.Branch`"

[[extra.records]]
id = "REQ-F-023"
area = "repository"
priority = "unset"

[[extra.records.criteria]]
id = "REQ-F-023.1"
given = "a GitLab project with no variable `DEPLOY_TARGET`, and a scenario on its own CI with `the project has the variables:` and the row `| DEPLOY_TARGET | staging |`"
when = "`a commit is pushed` runs"
then = "the pipeline the push starts reads `DEPLOY_TARGET` as `staging`, from a project variable that is neither masked, protected nor scoped"

[[extra.records.criteria]]
id = "REQ-F-023.2"
given = "a scenario that set `DEPLOY_TARGET`, which the project did not have"
when = "the scenario ends, whatever its outcome"
then = "the project has no variable `DEPLOY_TARGET`"

[[extra.records.criteria]]
id = "REQ-F-023.3"
given = "a project whose plain variable `DEPLOY_TARGET` is `prod`, and a scenario that sets it to `staging`"
when = "the scenario ends"
then = "`DEPLOY_TARGET` is `prod` again, with its protection as it was"

[[extra.records.criteria]]
id = "REQ-F-023.4"
given = "a GitLab project whose variable `DEPLOY_TARGET` is masked"
when = "`the project has the variables:` with a row `DEPLOY_TARGET` runs"
then = "the step fails, naming the variable, and none of the table's variables is changed"

[[extra.records.criteria]]
id = "REQ-F-023.5"
given = "a scenario with `the project has the variables:` and an Argo engine"
when = "you validate it"
then = "it is `INVALID`, with an `UNSUPPORTED-STEP` problem at the step's line"

+++

Each section below is one functional requirement: its title, the requirement in one sentence, why it is one, and its acceptance criteria, each with an anchor of its own. [Requirements](@/specification/requirements/_index.md) lists every requirement in one table, with its area, its priority and the features that deliver it.

## Describe CI behaviour in a closed vocabulary {#req-f-001}

The CLI shall bind every step of a scenario to one sentence of its closed vocabulary and check each value against its placeholder's type before the step acts.

This is the "single language": what a scenario may say is fixed, typed and the same whatever the provider; nobody writes step code.

{% <devlab.details summary="Source"> %}
The exact values are in [The language](@/reference/language.md#the-language) and [Configuration](@/reference/configuration.md#configuration).
{% </devlab.details> %}

## Trigger CI by changing the repository {#req-f-002}

When a step changes the repository, the CLI shall make the change in the configured Git host's project: a branch, staged files, the scenario's one commit, a merge request.

A CI reacts to Git events, so a scenario must cause the event whose effect it then asserts.

{% <devlab.details summary="Source"> %}
The exact values are in [The language](@/reference/language.md#the-language) and [Report directory](@/reference/report-directory.md).
{% </devlab.details> %}

## Follow a workflow and assert its jobs, logs and artifacts {#req-f-003}

While a step waits on a workflow, the CLI shall follow the workflow a Git event triggered or a step started and assert it, its jobs, their logs and their artifacts until the condition holds, cannot hold, or the scenario's timeout ends it.

The heart of the problem: find the workflow the change caused, wait on it with no sleep and no `within`, and assert how the CI behaved (order, start mode, logs, what it kept), not only whether a job ran.

{% <devlab.details summary="Source"> %}
The exact values are in [The language](@/reference/language.md#the-language) and [Configuration](@/reference/configuration.md#configuration).
{% </devlab.details> %}

## Assert on any engine {#req-f-004}

The CLI shall run a command's scenarios against the one repository, on GitLab or GitHub, and the one engine the configuration selects, the repository's own CI or Argo Workflows, a scenario naming neither.

"Regardless of the provider": the same feature file runs on GitLab CI, GitHub Actions or Argo Workflows, which is where a standard way of testing pays off.

{% <devlab.details summary="Source"> %}
The exact values are in [Configuration](@/reference/configuration.md#configuration) and [The language](@/reference/language.md#the-language).
{% </devlab.details> %}

## Check what CI published {#req-f-005}

The CLI shall offer sentences that fetch and check what a pipeline published: a file and its checksum, an archive's entries, a Maven or npm package and a container image.

A pipeline's behaviour includes what it leaves behind; asserting "the job passed" is not enough.

{% <devlab.details summary="Source"> %}
The exact values are in [The language](@/reference/language.md#the-language), [Configuration](@/reference/configuration.md#configuration) and [Executing a step](@/concepts/architecture/sauron-cli/executing-a-step.md).
{% </devlab.details> %}

## Check with programs and containers {#req-f-006}

The CLI shall offer sentences that run a scenario's file, a jar or a container and assert the exit code, the output and the error output of the last one run.

Some behaviour shows only when what the pipeline built is run: the scenario runs it and asserts the result, in the same language.

{% <devlab.details summary="Source"> %}
The exact values are in [The language](@/reference/language.md#the-language) and [Configuration](@/reference/configuration.md#configuration).
{% </devlab.details> %}

## Extend the vocabulary with plugins {#req-f-007}

Where the configuration declares a plugin, the CLI shall add its sentences to the vocabulary, call its operation when a step matches one, and configure it for a run only once its settings pass the schema it declares.

No closed vocabulary covers every team's CI; a plugin adds the checks of one domain without opening the language to step code, and a wrong setting stops the run at its start, never halfway through a scenario that already changed the repository.

{% <devlab.details summary="Source"> %}
The exact values are in [Configuration](@/reference/configuration.md#configuration), [The language](@/reference/language.md#the-language), [Hosting plugins](@/concepts/architecture/sauron-cli/hosting-plugins.md), [Settings schema](@/reference/plugin-contract.md#settings-schema) and [Protocol](@/reference/plugin-contract.md#protocol).
{% </devlab.details> %}

## Run a feature file or a project {#req-f-008}

When `sauron run <path> [<report-dir>]` is given a feature file or a project, the CLI shall run its scenarios, show their progress and, without colour, the totals, and exit non-zero when a feature file did not pass.

The one command that tests the CI; its exit code lets a pipeline gate on the verdict, and its lines and totals land in CI logs and files.

{% <devlab.details summary="Source"> %}
The exact values are in [`sauron run`](@/reference/commands.md#sauron-run) and [Units of test](@/concepts/units-of-test.md).
{% </devlab.details> %}

## Run scenarios concurrently, a group in order {#req-f-009}

The CLI shall run the scenarios in no group in parallel, within the run's concurrency, and the scenarios of a group one at a time in the order written.

Operating safely: CI tests are slow and share one repository and one engine, so the run must be fast without overloading the engine or letting scenarios that must not overlap collide.

{% <devlab.details summary="Source"> %}
The exact values are in [Units of test](@/concepts/units-of-test.md) and [`sauron run`](@/reference/commands.md#sauron-run).
{% </devlab.details> %}

## Clean up after each scenario {#req-f-010}

When a scenario ends, whatever its outcome, the CLI shall undo what the scenario created on the Git host and the engine and remove the scenario's files.

Operating safely: a test that triggers real CI must leave no branch, merge request, running pipeline or file behind, even when it fails, times out or is interrupted.

{% <devlab.details summary="Source"> %}
The exact values are in [Configuration](@/reference/configuration.md#configuration) and [The language](@/reference/language.md#the-language).
{% </devlab.details> %}

## Validate before running {#req-f-011}

When the user runs `sauron validate <path>`, the CLI shall check every feature file of the feature file or project without credentials, print `OK` or `INVALID` with a line for each problem, and exit non-zero when a file is invalid.

Operating safely: a mistake in a scenario is found before anything reaches the Git host or the engine, by anyone, with no token.

{% <devlab.details summary="Source"> %}
The exact values are in [`sauron validate`](@/reference/commands.md#sauron-validate), [Units of test](@/concepts/units-of-test.md) and [The language](@/reference/language.md#the-language).
{% </devlab.details> %}

## Discover the vocabulary {#req-f-012}

When the user runs `sauron show vocabulary` or `sauron export vocabulary`, or opens the web app's vocabulary page, the CLI shall show every sentence, placeholder type and dynamic value a scenario can use, as a document for tools or a page.

A closed language is usable only if its author can see every sentence that applies to their repository, engine and plugins, offline or behind a firewall too.

{% <devlab.details summary="Source"> %}
The exact values are in [The vocabulary](@/reference/commands.md#the-vocabulary) and [The vocabulary document](@/reference/vocabulary-document.md).
{% </devlab.details> %}

## Configure once: file, environment, flags {#req-f-013}

The CLI shall read its settings from one configuration file, `--config` or else the one in its home, a `SAURON_` variable overriding a key and `--set key=value` overriding both, and refuse an unknown key or a mistyped value by its path.

The configuration, never the scenario, says where and how; that is what lets one feature file serve several engines and keeps secrets out of files.

{% <devlab.details summary="Source"> %}
The exact values are in [Configuration](@/reference/configuration.md#configuration).
{% </devlab.details> %}

## A report for people and scripts {#req-f-014}

The CLI shall write a run's result to the report directory: the run's overview for scripts and, for each scenario, a folder with its overview and its steps as written.

A verdict on CI behaviour needs evidence a pipeline can gate on and a person can read: what ran where, which step failed and why.

{% <devlab.details summary="Source"> %}
The exact values are in [Report directory](@/reference/report-directory.md) and [Units of test](@/concepts/units-of-test.md).
{% </devlab.details> %}

## Stop gracefully {#req-f-015}

When a signal arrives during a run, the CLI shall cancel the run on the first SIGINT or SIGTERM and end the process on the next, and every scenario that ran shall still clean up.

Operating safely: stopping a run, by hand or from a CI job that is cancelled, must not leave branches, merge requests or pipelines behind.

{% <devlab.details summary="Source"> %}
The exact values are in [Signals](@/reference/commands.md#signals).
{% </devlab.details> %}

## Trace a run {#req-f-016}

The CLI shall record one trace per scenario of a run and write every span to the report, in the folder of the scenario whose trace it carries.

CI tests wait on outside systems; when one is slow or fails, the trace shows which step, which request and which plugin call.

{% <devlab.details summary="Source"> %}
The exact values are in [Telemetry](@/reference/telemetry.md) and [Report directory](@/reference/report-directory.md).
{% </devlab.details> %}

## Keep projects in Sauron's home {#req-f-017}

The CLI shall keep the projects the web app runs in Sauron's home, a local folder placed there or a Git clone added from the web app, each described by its index file, and shall remove a project only while none of its executions runs.

Operating safely: removing a project deletes its folder, which for a local project is the user's own files, so the removal is refused while an execution of the project runs.

{% <devlab.details summary="Source"> %}
The exact values are in [Projects](@/concepts/projects.md) and [The project's files](@/reference/configuration.md#project-files).
{% </devlab.details> %}

## Run an execution and watch it live {#req-f-018}

When the user starts an execution in the web app, the CLI shall run the selected scenarios as `sauron run` does and show their steps, logs and traces live.

A verdict on CI behaviour needs the same evidence in the web app as on the command line: what ran, which step failed and why.

{% <devlab.details summary="Source"> %}
The exact values are in [Web app](@/concepts/web-app.md) and [Report directory](@/reference/report-directory.md).
{% </devlab.details> %}

## Keep a bounded history of executions {#req-f-019}

The CLI shall keep, for each project, only the finished executions that `web.execution_cache` allows, and remove an execution whole: its record, its report directory and its checkout.

Operating safely: every execution keeps a report directory in Sauron's home, and a Git project's execution a checkout too, so what is kept has a bound.

{% <devlab.details summary="Source"> %}
The exact values are in [`web`](@/reference/configuration.md#web) and [Executions kept](@/concepts/web-app.md#executions-kept).
{% </devlab.details> %}

## Set a project's shared values in the web app {#req-f-020}

The CLI shall let the user set and remove a project's shared parameter values in the web app, checked against each parameter's type, keeping a local project's in its values file and a Git project's outside its repository.

Values shared by every execution change more often than the scenarios do, and editing a file by hand, or a file a fetch resets, is the friction the web app removes.

{% <devlab.details summary="Source"> %}
The exact values are in [Projects](@/concepts/web-app.md#projects) and [The values file](@/reference/configuration.md#values-file).
{% </devlab.details> %}

## Offer Sauron's operations to AI agents {#req-f-021}

The CLI shall offer the web app's operations and the vocabulary to an AI agent as MCP tools.

An operator asks an AI agent to write feature files and run them; without tools, the agent learns the web API by hand and cannot wait for an execution to end.

{% <devlab.details summary="Source"> %}
The exact values are in [AI agents](@/concepts/ai-agents.md) and [Connect an MCP client](@/tasks/connect-an-mcp-client.md).
{% </devlab.details> %}

## Run scenarios with a preset of parameter values {#req-f-022}

The CLI shall let a scenario name, by a tag, a preset file of its project whose parameter values it reads, after the values given to the run and before the project's values.

Scenarios meant for different stages run side by side in one run, instead of one run per stage given its values by hand.

{% <devlab.details summary="Source"> %}
The exact values are in [Presets](@/concepts/units-of-test.md#presets) and [Preset files](@/reference/configuration.md#preset-files).
{% </devlab.details> %}

## Put plain project variables in place for a scenario {#req-f-023}

When a step names variables of the project, the CLI shall set each as a plain variable of the project's CI for the scenario, and put the project's variables back after it.

A run that a push or a merge request starts carries no variables of its own, so a scenario whose pipeline needs one must find it on the project.

{% <devlab.details summary="Source"> %}
The exact values are in [Variables](@/reference/language.md#variables) and [Permissions](@/reference/permissions.md).
{% </devlab.details> %}
