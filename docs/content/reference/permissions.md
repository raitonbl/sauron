+++
title = "Permissions"
description = "What each credential Sauron uses must be allowed to do, and nothing more: the repository's token on GitHub or GitLab, the Argo Server's token, the registries' logins and the host's git."
weight = 100

[extra]
kind = "reference"
audience = ["operator", "security"]
+++

Sauron acts with the credentials you give it. This page lists, for each system, what Sauron does there and the narrowest permission that allows it. Where each credential is set is in [Configuration](@/reference/configuration.md). How Sauron keeps a credential out of its output is in [What is masked](@/reference/telemetry.md#what-is-masked).

Sauron authenticates with one token per Git host, the `token` of [`repository`](@/reference/configuration.md#repository). It writes to the repository through the host's REST API only: it never runs `git push` with that token. Packages and images never use it, except a server whose `security.type` is `repository` ([Registries](#registries)).

| Credential | Set in | Sauron uses it for | Permissions |
|---|---|---|---|
| The repository's token | [`repository`](@/reference/configuration.md#repository) | The Git host's API: files, commits, branches, merge requests and the repository's own CI | [GitHub](#github), [GitLab](#gitlab) |
| An Argo engine's token | [`engines`](@/reference/configuration.md#engines) | The Argo Server's API | [Argo Workflows](#argo-workflows) |
| A server's credential | [`http`](@/reference/configuration.md#http) servers, named by [`registries`](@/reference/configuration.md#registries) | Downloads, and the Maven and npm registries | [Registries](#registries) |
| The host's registry logins | Docker's or Podman's login | Image manifests and configs, and the images containers run | [Registries](#registries) |
| The host's git credentials | git's credential helper or SSH configuration | Cloning and fetching a Git project | [Project clones](#project-clones) |

## GitHub {#github}

Sauron accepts a personal access token, fine-grained or classic. The narrowest is a fine-grained token whose repository access is only the scenario's repository. A classic token reaches every repository its user can reach. A GitHub App is not supported: approving a deployment needs a user who is a required reviewer of the environment.

### Token sets {#github-token-sets}

GitHub always grants a fine-grained token Metadata: read. Write access to a permission includes its read access.

| Set | Fine-grained permissions | Classic scopes | What it allows |
|---|---|---|---|
| Observe only | Metadata: read, Contents: read, Pull requests: read, Actions: read | `repo`, which grants write as well: no classic scope reads a private repository without it | Every row of [By sentence](#github-by-sentence) whose permission is read |
| Full | Metadata: read, Contents: write, Pull requests: write, Actions: write. Add Deployments: write only for `a user triggers job "{string}"`, Variables: write only for `the project has the variables {table}`, and Workflows: write only to stage a file under `.github/workflows/` | `repo`. Add `workflow` only to stage a file under `.github/workflows/` | Every row |

**The observe-only set changes nothing on the repository.** A step that commits, opens a pull request or starts a workflow fails with GitHub's refusal, so the set fits a scenario that names an existing branch or merge request and runs on an Argo engine. **Its limit is the cleanup:** cancelling an unfinished run, deleting a branch and closing a pull request are writes. A token between the two sets meets that limit: with Contents: write and no Actions: write, a commit starts the repository's push workflows, the scenario follows the run, and the cleanup's cancel is refused. The cleanup then reports the error, and the run goes on until it ends by itself.

### By sentence {#github-by-sentence}

Each row is one call of GitHub's REST API, with the sentences that make it. Sentences are those of [the vocabulary](@/reference/commands.md#the-vocabulary). With an Argo engine, the rows under `/actions/` are not called; the others are.

| Sentences | REST call | Fine-grained permission | Classic scope |
|---|---|---|---|
| `the project "{string}"` | `GET /repos/{owner}/{repo}` | Metadata: read | `repo` |
| `the branch "{string}"`; the commit of `a commit is pushed` or `a merge request is opened into "{string}"`: whether a branch it creates exists, and the last commit of the branch it starts from | `GET /repos/{owner}/{repo}/git/ref/heads/{branch}` | Contents: read | `repo` |
| The commit: the tree of the branch's last commit | `GET /repos/{owner}/{repo}/git/commits/{commit_sha}` | Contents: read | `repo` |
| The commit: the staged files as a tree | `POST /repos/{owner}/{repo}/git/trees` | Contents: write | `repo` |
| The commit itself | `POST /repos/{owner}/{repo}/git/commits` | Contents: write | `repo` |
| The commit on a branch that `a new branch "{string}" based on "{string}"` or `a new branch matching "{glob}" based on "{string}"` names: the branch created | `POST /repos/{owner}/{repo}/git/refs` | Contents: write; also Workflows: write when a staged file is under `.github/workflows/` | `repo`; also `workflow` in that case |
| The commit on the branch of `the branch "{string}"` or of an open merge request: the branch moved | `PATCH /repos/{owner}/{repo}/git/refs/heads/{branch}` | Contents: write; also Workflows: write when a staged file is under `.github/workflows/` | `repo`; also `workflow` in that case |
| Cleanup: the branch the scenario created, deleted | `DELETE /repos/{owner}/{repo}/git/refs/heads/{branch}` | Contents: write | `repo` |
| `the maven project version is staged as "{string}"`, `the npm package version is staged as "{string}"`, `the go version is staged as "{string}"`, `the go toolchain is staged as "{string}"` and their `in "{string}"` forms: the file read | `GET /repos/{owner}/{repo}/contents/{path}` | Contents: read | `repo` |
| `the merge request {int} is open` | `GET /repos/{owner}/{repo}/pulls/{pull_number}` | Pull requests: read, or Contents: read | `repo` |
| `a merge request is opened into "{string}"` | `POST /repos/{owner}/{repo}/pulls` | Pull requests: write | `repo` |
| Cleanup: the pull request the scenario opened, closed, unless `execution.post_execution_cleanup.enabled` is `false` | `PATCH /repos/{owner}/{repo}/pulls/{pull_number}` | Pull requests: write | `repo` |
| `the workflow is started on the branch`, `the workflow is started on the commit` and their `with the variables {table}` forms: the workflow `using workflow "{glob}"` names | `GET /repos/{owner}/{repo}/actions/workflows` | Actions: read | `repo` |
| The same sentences: the `workflow_dispatch` event | `POST /repos/{owner}/{repo}/actions/workflows/{workflow_id}/dispatches` | Actions: write | `repo` |
| `a workflow should be triggered`, `no workflow should be triggered`, and finding the run of a push, a pull request or a dispatch that returns no run | `GET /repos/{owner}/{repo}/actions/runs` | Actions: read | `repo` |
| `the workflow status should be {status}`, `the workflow should take at most {duration}`, `the workflow should take at least {duration}`; the commit check of `the workflow is started on the commit`; cleanup: whether the run has completed | `GET /repos/{owner}/{repo}/actions/runs/{run_id}` | Actions: read | `repo` |
| Cleanup: the scenario's unfinished run, cancelled | `POST /repos/{owner}/{repo}/actions/runs/{run_id}/cancel` | Actions: write | `repo` |
| `the jobs should be {table}`, `the jobs should be exactly {table}`, and the sentences that start with `job "{string}"` or `no job "{string}"`; the wait of `a user triggers job "{string}"` | `GET /repos/{owner}/{repo}/actions/runs/{run_id}/jobs` | Actions: read | `repo` |
| `job "{string}" log should contain "{string}"` and the other `job "{string}" log` sentences | `GET /repos/{owner}/{repo}/actions/jobs/{job_id}/logs` | Actions: read | `repo` |
| `the workflow should have an artifact "{string}"`, `the workflow should have the artifacts {table}`, and the sentences that start with `the workflow artifact "{string}"` | `GET /repos/{owner}/{repo}/actions/runs/{run_id}/artifacts` | Actions: read | `repo` |
| `the workflow artifact "{string}" is downloaded as "{string}"` and every sentence that reads a workflow artifact's content | `GET /repos/{owner}/{repo}/actions/artifacts/{artifact_id}/zip` | Actions: read | `repo` |
| `a user triggers job "{string}"`: the run's pending deployments | `GET /repos/{owner}/{repo}/actions/runs/{run_id}/pending_deployments` | Actions: read | `repo` |
| `a user triggers job "{string}"`: the approval | `POST /repos/{owner}/{repo}/actions/runs/{run_id}/pending_deployments` | Deployments: write | `repo` |
| `the project has the variables {table}`: the repository's variables | `GET /repos/{owner}/{repo}/actions/variables` | Variables: read | `repo` |
| The same sentence: a variable the repository lacks, created | `POST /repos/{owner}/{repo}/actions/variables` | Variables: write | `repo` |
| The same sentence: a variable the repository has, updated; cleanup: its old value put back | `PATCH /repos/{owner}/{repo}/actions/variables/{name}` | Variables: write | `repo` |
| Cleanup: the variable the scenario created, deleted | `DELETE /repos/{owner}/{repo}/actions/variables/{name}` | Variables: write | `repo` |

A job log and a workflow artifact are served from an address GitHub redirects to. Sauron fetches an artifact from it without the token.

### What the token's user needs {#github-user}

- **Approving a deployment** needs the token's user to be a required reviewer of the environment. Sauron approves only the environments GitHub says that user can approve, and the step fails when there is none.
- **Branch protection and rulesets** apply to Sauron's commits as they apply to the token's user. A rule that refuses a direct update of a branch refuses the commit of `the branch "{string}"` there.
- **An organization that requires approval of fine-grained tokens** leaves the token pending until an administrator approves it. Until then it reads only public resources.

### Check the token {#github-check}

Run these without Sauron, with `<token>` the repository's token and `OWNER/REPO` the project:

1. `curl -sS -o /dev/null -D - -H "Authorization: Bearer <token>" https://api.github.com/repos/OWNER/REPO`. A `200` status says the token reaches the repository. For a classic token, the `X-OAuth-Scopes` header lists its scopes: `repo`, and `workflow` when it needs it.
2. For a fine-grained token, call a read of each permission of the observe-only set the same way: `/repos/OWNER/REPO/contents/`, `/repos/OWNER/REPO/pulls?per_page=1` and `/repos/OWNER/REPO/actions/runs?per_page=1`. Each response's `X-Accepted-GitHub-Permissions` header names the permission the call needs, and a `403` status says the token lacks it.
3. A write cannot be checked without writing. The token's page, under **Settings**, **Developer settings**, **Personal access tokens**, **Fine-grained tokens**, lists its permissions; compare them with [Token sets](#github-token-sets).
4. For `a user triggers job "{string}"`, read `/repos/OWNER/REPO/actions/runs/RUN_ID/pending_deployments` of a run that waits: `current_user_can_approve` must be `true` for its environment.

GitHub's references: [Permissions required for fine-grained personal access tokens](https://docs.github.com/en/rest/authentication/permissions-required-for-fine-grained-personal-access-tokens), [Scopes for OAuth apps](https://docs.github.com/en/apps/oauth-apps/building-oauth-apps/scopes-for-oauth-apps), [Troubleshooting the REST API](https://docs.github.com/en/rest/using-the-rest-api/troubleshooting-the-rest-api), [Managing your personal access tokens](https://docs.github.com/en/authentication/keeping-your-account-and-data-secure/managing-your-personal-access-tokens), [Review pending deployments for a workflow run](https://docs.github.com/en/rest/actions/workflow-runs#review-pending-deployments-for-a-workflow-run).

## GitLab {#gitlab}

GitLab checks two things on each call: what the token allows, and the role of the token's user in the project. Sauron accepts four kinds of token:

| Token | Reach | Whose role applies |
|---|---|---|
| Project access token | Its project | Its bot user's, chosen when the token is made |
| Group access token | The projects of its group | Its bot user's |
| Personal access token | Every project of its user | Its user's |
| Fine-grained personal access token | The resources and permissions chosen when it is made | Its user's |

The first three carry scopes. A fine-grained token carries a permission per resource instead, such as Pipeline: Create; GitLab made it generally available in GitLab 19.2. The narrowest token is a project access token, or a fine-grained token limited to the project.

### Token sets {#gitlab-token-sets}

| Set | Scope | Role | Fine-grained permissions | What it allows |
|---|---|---|---|---|
| Observe only | `read_api` | Reporter | Project: Read, Branch: Read, Repository: Read, Merge Request: Read, Pipeline: Read, Job: Read, Job Artifact: Read | Every row of [By sentence](#gitlab-by-sentence) whose scope is `read_api` |
| Full | `api` | Developer; Maintainer for `the project has the variables {table}` | The observe-only permissions, and Commit: Create, Branch: Delete, Merge Request: Create, Merge Request: Update, Pipeline: Create, Pipeline: Update, Job: Run | Every row |

`read_api` cannot write, and `write_repository` cannot commit through the API, so the full set needs `api`.

**The observe-only set changes nothing on the project.** A step that commits, opens a merge request, starts a pipeline or plays a job fails with GitLab's refusal, so the set fits a scenario that names an existing branch or merge request and runs on an Argo engine. **Its limit is the cleanup:** cancelling an unfinished pipeline, deleting a branch and closing a merge request are writes. A project that lets fewer roles cancel than commit meets that limit with the full set too: when **Minimum role required to cancel a pipeline or job** is above the token's role, a commit starts the push pipelines, the scenario follows the pipeline, and the cleanup's cancel is refused. The cleanup then reports the error, and the pipeline goes on until it ends by itself.

### By sentence {#gitlab-by-sentence}

Each row is one call of GitLab's API, with the sentences that make it. Sentences are those of [the vocabulary](@/reference/commands.md#the-vocabulary). With an Argo engine, the rows about pipelines, jobs and project variables are not called; the others are.

| Sentences | API call | Scope | Minimum role, and what protection adds | Fine-grained permission |
|---|---|---|---|---|
| `the project "{string}"` | `GET /projects/:id` | `read_api` | Reporter | Project: Read |
| `the branch "{string}"`; the commit of `a commit is pushed` or `a merge request is opened into "{string}"`: whether a branch it creates exists | `GET /projects/:id/repository/branches/:branch` | `read_api` | Reporter | Branch: Read |
| `the file "{string}" is staged with {docstring}`: whether the file exists, and its last commit | `HEAD /projects/:id/repository/files/:file_path` | `read_api` | Reporter | Repository: Read |
| `the maven project version is staged as "{string}"`, `the npm package version is staged as "{string}"`, `the go version is staged as "{string}"`, `the go toolchain is staged as "{string}"` and their `in "{string}"` forms: the file read | `GET /projects/:id/repository/files/:file_path` | `read_api` | Reporter | Repository: Read |
| `a commit is pushed`, and `a merge request is opened into "{string}"` with staged files | `POST /projects/:id/repository/commits` | `api` | Developer. A protected branch needs a role allowed to push to it | Commit: Create |
| Cleanup: the branch the scenario created, deleted | `DELETE /projects/:id/repository/branches/:branch` | `api` | Developer | Branch: Delete |
| `the merge request {int} is open` | `GET /projects/:id/merge_requests/:merge_request_iid` | `read_api` | Reporter | Merge Request: Read |
| `a merge request is opened into "{string}"` | `POST /projects/:id/merge_requests` | `api` | Developer | Merge Request: Create |
| Cleanup: the merge request the scenario opened, closed, unless `execution.post_execution_cleanup.enabled` is `false` | `PUT /projects/:id/merge_requests/:merge_request_iid` | `api` | Developer | Merge Request: Update |
| `the workflow is started on the merge request` | `POST /projects/:id/merge_requests/:merge_request_iid/pipelines` | `api` | Developer. On a protected branch, the user must be allowed to merge or push to it | Merge Request: Update |
| `the workflow is started on the branch`, `the workflow is started on the commit` | `POST /projects/:id/pipeline` | `api` | Developer. On a protected branch, the user must be allowed to merge or push to it. Their `with the variables {table}` forms also need the project's minimum role to use pipeline variables | Pipeline: Create |
| `a workflow should be triggered`, `no workflow should be triggered`, and finding the pipeline of a push or a merge request | `GET /projects/:id/pipelines` | `read_api` | Reporter | Pipeline: Read |
| `the workflow status should be {status}`, `the workflow should take at most {duration}`, `the workflow should take at least {duration}`; the pipeline's number for the GraphQL read; cleanup: whether the pipeline has finished | `GET /projects/:id/pipelines/:pipeline_id` | `read_api` | Reporter | Pipeline: Read |
| Cleanup: the scenario's unfinished pipeline, cancelled | `POST /projects/:id/pipelines/:pipeline_id/cancel` | `api` | Developer, unless **Minimum role required to cancel a pipeline or job** asks more | Pipeline: Update |
| `the jobs should be {table}`, `the jobs should be exactly {table}`, and the sentences that start with `job "{string}"` or `no job "{string}"`; the wait of `a user triggers job "{string}"` | `GET /projects/:id/pipelines/:pipeline_id/jobs` | `read_api` | Reporter | Pipeline: Read |
| `the jobs should be {table}` and `the jobs should be exactly {table}` with a `start` column: which jobs are manual, through the GraphQL field `manualJob` | `POST /api/graphql`, a query of `project`, `pipeline` and `jobs` | `read_api` | Reporter | Project: Read, Pipeline: Read, Job: Read |
| `job "{string}" log should contain "{string}"` and the other `job "{string}" log` sentences | `GET /projects/:id/jobs/:job_id/trace` | `read_api` | Reporter | Job: Read |
| `job "{string}" should have an artifact "{string}"`, `job "{string}" should have the artifacts {table}`, and the sentences that start with `job "{string}" artifact "{string}"` | `GET /projects/:id/jobs/:job_id/artifacts/*artifact_path` | `read_api` | Reporter. A job with `artifacts:public: false` needs Developer | Job Artifact: Read |
| `job "{string}" artifacts are downloaded as "{string}"` and the sentences that start with `job "{string}" artifacts` | `GET /projects/:id/jobs/:job_id/artifacts` | `read_api` | Reporter. A job with `artifacts:public: false` needs Developer | Job Artifact: Read |
| `a user triggers job "{string}"` and its `with the variables {table}` form | `POST /projects/:id/jobs/:job_id/play` | `api` | Developer. On a protected branch, the user must be allowed to merge or push to it. For a protected environment, the user must be allowed to deploy to it | Job: Run |
| `the project has the variables {table}`: the project's variables | `GET /projects/:id/variables` | `api` | Maintainer | — |
| The same sentence: a variable the project lacks, created | `POST /projects/:id/variables` | `api` | Maintainer | — |
| The same sentence: a variable the project has, updated; cleanup: its old value and protection put back | `PUT /projects/:id/variables/:key` | `api` | Maintainer | — |
| Cleanup: the variable the scenario created, deleted | `DELETE /projects/:id/variables/:key` | `api` | Maintainer | — |

### What the token's user needs {#gitlab-user}

- **Protected branches and environments.** The rows above say what each adds. For a project or group access token, the user is the token's bot, so the bot must be allowed.
- **Pipeline variables.** The project setting **Minimum role to use pipeline variables** can be `no_one_allowed`. On GitLab.com that is the default for a project in a namespace made since GitLab 17.7. GitLab then refuses a pipeline that a scenario starts with variables: `Insufficient permissions to set pipeline variables`.
- **Cancelling.** **Minimum role required to cancel a pipeline or job** (GitLab Premium and Ultimate) can ask for Maintainer, or let no one cancel. The cleanup's cancel then needs that role.
- **Enforced fine-grained tokens.** A top-level group can require fine-grained personal access tokens after a date. A personal access token with scopes then fails on the group's projects; project and group access tokens keep working.

### Check the token {#gitlab-check}

Run these without Sauron, with `<token>` the repository's token, `gitlab.example.com` the host and `PROJECT` the project's ID or URL-encoded path:

1. `curl -sS -H "PRIVATE-TOKEN: <token>" https://gitlab.example.com/api/v4/personal_access_tokens/self`. `scopes` lists the token's scopes: `api` for the full set, `read_api` for observe only. A fine-grained token lists `granular_scopes` instead, from GitLab 19.5.
2. `curl -sS -H "PRIVATE-TOKEN: <token>" https://gitlab.example.com/api/v4/projects/PROJECT`. `permissions.project_access.access_level`, or `permissions.group_access.access_level`, is the role: 20 is Reporter, 30 Developer and 40 Maintainer.
3. Under the project's **Settings**, **CI/CD**, read **Minimum role to use pipeline variables** (in **Variables**) and **Minimum role required to cancel a pipeline or job** (in **General pipelines**), and the protected branches and environments a scenario uses.

GitLab's references: [Token scopes](https://docs.gitlab.com/security/tokens/access_token_scopes/), [Fine-grained personal access tokens](https://docs.gitlab.com/auth/tokens/fine_grained_access_tokens/), [Fine-grained permissions for the REST API](https://docs.gitlab.com/auth/tokens/fine_grained_access_tokens_rest/), [Fine-grained permissions for the GraphQL API](https://docs.gitlab.com/auth/tokens/fine_grained_access_tokens_graphql/), [Roles and permissions](https://docs.gitlab.com/user/permissions/), [Project access tokens](https://docs.gitlab.com/user/project/settings/project_access_tokens/), [Personal access tokens API](https://docs.gitlab.com/api/personal_access_tokens/), [Restrict pipeline variables](https://docs.gitlab.com/ci/variables/#restrict-pipeline-variables), [Restrict roles that can cancel pipelines or jobs](https://docs.gitlab.com/ci/pipelines/settings/#restrict-roles-that-can-cancel-pipelines-or-jobs).

## Argo Workflows {#argo-workflows}

When the engine has a `token`, Sauron sends it as `Authorization: Bearer <token>`. Without one, Sauron sends no `Authorization` header. The identity the Argo Server then acts with depends on its auth mode:

- `client`, Argo's default: the token is a Kubernetes service account's token, set without the `Bearer ` prefix. The Argo Server acts with it, so bind the role below to that service account in the engine's namespace.
- `server`: leave `token` unset. The Argo Server acts with its own service account, which needs the role below.

| What Sauron does | Argo Server API | Resource | Verbs |
|---|---|---|---|
| Lists the workflow templates to find the one it starts | `GET /api/v1/workflow-templates/{namespace}` | `workflowtemplates.argoproj.io` | `list` |
| Submits a workflow from a WorkflowTemplate | `POST /api/v1/workflows/{namespace}/submit` | `workflows.argoproj.io` | `create` |
| Reads a workflow: its nodes, outputs and artifact names | `GET /api/v1/workflows/{namespace}/{name}` | `workflows.argoproj.io` | `get` |
| Reads a step's log | `GET /api/v1/workflows/{namespace}/{name}/log` | `workflows.argoproj.io`, `pods`, `pods/log` | `get`; `list`, `watch`; `get` |
| Sets a suspended node's outputs | `PUT /api/v1/workflows/{namespace}/{name}/set` | `workflows.argoproj.io` | `get`, `update` |
| Resumes a suspended node | `PUT /api/v1/workflows/{namespace}/{name}/resume` | `workflows.argoproj.io` | `get`, `update` |
| Stops a workflow when it cancels or cleans up | `PUT /api/v1/workflows/{namespace}/{name}/stop` | `workflows.argoproj.io` | `get`, `patch` |

```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: sauron
  namespace: ci
rules:
  - apiGroups: [argoproj.io]
    resources: [workflowtemplates]
    verbs: [list]
  - apiGroups: [argoproj.io]
    resources: [workflows]
    verbs: [create, get, update, patch]
  - apiGroups: [""]
    resources: [pods]
    verbs: [list, watch]
  - apiGroups: [""]
    resources: [pods/log]
    verbs: [get]
```

The workflow's own pods run with the service account its template names, not with this one.

Argo's references: [Argo Server auth mode](https://argo-workflows.readthedocs.io/en/latest/argo-server-auth-mode/), [Access token](https://argo-workflows.readthedocs.io/en/latest/access-token/), [Workflow RBAC](https://argo-workflows.readthedocs.io/en/latest/workflow-rbac/), [Kubernetes RBAC](https://kubernetes.io/docs/reference/access-authn-authz/rbac/).

## Registries {#registries}

Sauron only reads from a registry. It never publishes.

| Registry | Credential and permission | Where it is set |
|---|---|---|
| GitHub Packages, Maven (`maven.pkg.github.com`) | A classic personal access token with `read:packages`, whose user can read the package | A server of `http`, `basic` (the user's name, the token as password) or `maven`, named by `registries.maven.server` |
| GitHub Packages, npm (`npm.pkg.github.com`) | A classic personal access token with `read:packages` | A server of `http`, `bearer`, named by `registries.npm.server`, or `_authToken` in the host's `.npmrc` |
| GitHub Container registry (`ghcr.io`) | A classic personal access token with `read:packages`. A public image needs none | The host's login: `docker login ghcr.io` or `podman login ghcr.io` |
| GitLab package registry, Maven or npm | A deploy token with `read_package_registry`, or a token with `read_api`. GitLab's npm registry page asks for `api` | A server of `http`, or the host's `.npmrc` |
| GitLab container registry | A token with `read_registry` | The host's login |
| Any other registry | The registry's own read permission | A server of `http`, the host's tool files, or the host's login |

{% <devlab.callout type="warning"> %}
**GitHub Packages accept only a classic token.** The repository's fine-grained token cannot read them, so give the server its own classic token with `read:packages`, not the `repository` security type.
{% </devlab.callout> %}

**Images never use `http` servers.** Sauron and the container runtime read and pull with the host's logins.

References: [GitHub Packages permissions](https://docs.github.com/en/packages/learn-github-packages/about-permissions-for-github-packages), [Working with the Container registry](https://docs.github.com/en/packages/working-with-a-github-packages-registry/working-with-the-container-registry), [GitLab container registry authentication](https://docs.gitlab.com/user/packages/container_registry/authenticate_with_container_registry/), [GitLab package registry tokens](https://docs.gitlab.com/user/packages/package_registry/supported_functionality/#authenticate-with-the-registry).

## Project clones {#project-clones}

Sauron clones and fetches a Git project with the host's git and its credentials, and never pushes to it ([Adding a project](@/concepts/projects.md#adding-a-project)). Read access is enough.

| Host | Permission |
|---|---|
| GitHub | A fine-grained token with Contents: read, or a classic token with `repo` for a private repository |
| GitLab | A token with `read_repository` |
| Any host over SSH | A key with read access to the repository |

References: [Managing your personal access tokens](https://docs.github.com/en/authentication/keeping-your-account-and-data-secure/managing-your-personal-access-tokens), [GitLab personal access tokens](https://docs.gitlab.com/user/profile/personal_access_tokens/).
