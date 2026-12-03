+++
title = "Permissions"
description = "What each credential Sauron uses must be allowed to do, and nothing more: the repository's token on GitHub or GitLab, the Argo Server's token, the registries' logins and the host's git."
weight = 100

[extra]
kind = "reference"
audience = ["operator", "security"]
+++

Sauron acts with the credentials you give it. This page lists, for each system, what Sauron does there and the narrowest permission that allows it. Where each credential is set is in [Configuration](@/reference/configuration.md). How Sauron keeps a credential out of its output is in [What is masked](@/reference/telemetry.md#what-is-masked).

Sauron authenticates with tokens. On GitHub that is a personal access token, fine-grained or classic. A GitHub App is not supported.

| Credential | Set in | Sauron uses it for | Permissions |
|---|---|---|---|
| The repository's token | [`repository`](@/reference/configuration.md#repository) | The Git host's API: files, commits, branches, merge requests and the repository's own CI | [GitHub](#github), [GitLab](#gitlab) |
| An Argo engine's token | [`engines`](@/reference/configuration.md#engines) | The Argo Server's API | [Argo Workflows](#argo-workflows) |
| A server's credential | [`http`](@/reference/configuration.md#http) servers, named by [`registries`](@/reference/configuration.md#registries) | Downloads, and the Maven and npm registries | [Registries](#registries) |
| The host's registry logins | Docker's or Podman's login | Image manifests and configs, and the images containers run | [Registries](#registries) |
| The host's git credentials | git's credential helper or SSH configuration | Cloning and fetching a Git project | [Project clones](#project-clones) |

## GitHub {#github}

The narrowest token is a fine-grained personal access token limited to the one repository, with the repository permissions below. GitHub always grants Metadata read. A classic personal access token needs the `repo` scope, which reaches every repository its user can reach.

| What Sauron does | Fine-grained permission | Classic scope |
|---|---|---|
| Reads the repository, a branch and a file | Metadata: read, Contents: read | `repo` |
| Commits to a branch, creates a branch and deletes the branch it created | Contents: read and write | `repo` |
| Opens a pull request, reads it and closes it when it cleans up | Pull requests: read and write | `repo` |
| Lists workflows and runs, reads jobs, job logs and artifacts | Actions: read | `repo` |
| Starts a workflow by its `workflow_dispatch` event and cancels a run | Actions: read and write | `repo` |
| Approves a run's pending deployments | Deployments: read and write | `repo` |

- **Approving a deployment** needs the token's user to be a required reviewer of the environment as well. Sauron approves only the environments GitHub says that user can approve, and the step fails when there is none.
- **The token acts as its user.** Branch protection and rulesets apply to Sauron's commits as they apply to that user.

GitHub's references: [Permissions required for fine-grained personal access tokens](https://docs.github.com/en/rest/authentication/permissions-required-for-fine-grained-personal-access-tokens), [Scopes for OAuth apps](https://docs.github.com/en/apps/oauth-apps/building-oauth-apps/scopes-for-oauth-apps), [Review pending deployments for a workflow run](https://docs.github.com/en/rest/actions/workflow-runs#review-pending-deployments-for-a-workflow-run).

## GitLab {#gitlab}

GitLab gives a token scopes, and gives its user a role in the project. For a project or group access token, that user is the token's bot. Sauron needs the `api` scope: `read_api` cannot write, and `write_repository` cannot commit through the API. Sauron also needs the Developer role. The narrowest token is a project access token with the Developer role and the `api` scope.

| What Sauron does | Role |
|---|---|
| Reads the project, a branch, a file, a merge request, pipelines, jobs, job logs and artifacts | Reporter |
| Commits to a branch and creates a branch | Developer. A protected branch needs a role allowed to push to it |
| Deletes the branch it created | Developer |
| Creates a merge request and closes it when it cleans up | Developer |
| Starts a pipeline on a branch or for a merge request | Developer. On a protected branch, the user must be allowed to merge or push to it |
| Starts a pipeline with variables | As above, and at least the project's minimum role to use pipeline variables |
| Plays a manual job | Developer. On a protected branch, the user must be allowed to merge or push to it. For a protected environment, the user must be allowed to deploy to it |
| Cancels a pipeline | Developer, unless the project's pipeline settings restrict who can cancel |

- **Pipeline variables.** The project setting for the minimum role that may use pipeline variables can be `no_one_allowed`. On GitLab.com that is the default for a project in a namespace made since GitLab 17.7. GitLab then refuses a pipeline that a scenario starts with variables: `Insufficient permissions to set pipeline variables`.

GitLab's references: [Token scopes](https://docs.gitlab.com/security/tokens/access_token_scopes/), [Roles and permissions](https://docs.gitlab.com/user/permissions/), [Project access tokens](https://docs.gitlab.com/user/project/settings/project_access_tokens/), [Restrict pipeline variables](https://docs.gitlab.com/ci/variables/#restrict-pipeline-variables).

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

- **GitHub Packages accept only a classic token.** The repository's fine-grained token cannot read them, so give the server its own classic token, not the `repository` security type.
- **Images never use `http` servers.** Sauron and the container runtime read and pull with the host's logins.

References: [GitHub Packages permissions](https://docs.github.com/en/packages/learn-github-packages/about-permissions-for-github-packages), [Working with the Container registry](https://docs.github.com/en/packages/working-with-a-github-packages-registry/working-with-the-container-registry), [GitLab container registry authentication](https://docs.gitlab.com/user/packages/container_registry/authenticate_with_container_registry/), [GitLab package registry tokens](https://docs.gitlab.com/user/packages/package_registry/supported_functionality/#authenticate-with-the-registry).

## Project clones {#project-clones}

Sauron clones and fetches a Git project with the host's git and its credentials, and never pushes to it ([Adding a project](@/concepts/projects.md#adding-a-project)). Read access is enough.

| Host | Permission |
|---|---|
| GitHub | A fine-grained token with Contents: read, or a classic token with `repo` for a private repository |
| GitLab | A token with `read_repository` |
| Any host over SSH | A key with read access to the repository |

References: [Managing your personal access tokens](https://docs.github.com/en/authentication/keeping-your-account-and-data-secure/managing-your-personal-access-tokens), [GitLab personal access tokens](https://docs.gitlab.com/user/profile/personal_access_tokens/).
