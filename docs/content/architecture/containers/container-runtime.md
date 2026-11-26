+++
title = "Container runtime"
description = "The container runtime: Docker or Podman, driven through its CLI on the host of the Sauron CLI, which runs the containers a scenario starts and pulls their images."
weight = 6

[extra]
kind = "view"
audience = ["operator", "developer", "security"]
level = "overview"
view = "c2"
diagram = "c2-container-runtime"
+++

The container runtime is Docker or Podman. The Sauron CLI drives it through the `docker` or `podman` CLI on its own host when a scenario runs or starts a container. This view shows the runtime between the CLI and the container registry; the sections below say which runtime is used and which engine it reaches, what each container sentence does, and what a container gets and leaves behind. The [Overview](@/architecture/containers/overview.md) shows it among the other containers.

{{ <diagram src="c2-container-runtime" alt="Inside the Sauron boundary, the Sauron CLI runs, starts, execs in and removes containers with the container runtime, through the docker or podman CLI. The container runtime pulls each image from the container registry, in the Artifactory boundary. The CLI also reads image manifests and configs from the container registry, over HTTP." /> }}

The CLI runs, starts, execs in and removes containers with the runtime's own CLI, and the runtime pulls the image of each container from the container registry. The image sentences are another path: the CLI reads an image's manifest and config from the container registry itself, over HTTP, with no daemon and no layers, so checking an image needs no runtime.

| Element | Type | Role | Details |
|---|---|---|---|
| {{ <ref id="ctr.cli" /> }} | Container | Runs the container sentences of a scenario, and removes the containers it started | Go; calls the runtime's CLI |
| {{ <ref id="ctr.containerruntime" /> }} | Container | Runs the containers a scenario names | Docker or Podman |
| {{ <ref id="ctr.containerregistry" /> }} | External container | Hosts the images | HTTP; the credentials are the host's |

## Docker or Podman

`registries.container.provider` names the CLI the containers run with: `docker`, the default, or `podman`; any other value fails the load. Docker and Podman take the same arguments, so the provider is only the binary's name.

The provider's CLI gets the engine variables the host sets: `DOCKER_HOST`, `DOCKER_CONTEXT`, `DOCKER_CONFIG`, `DOCKER_TLS_VERIFY`, `DOCKER_CERT_PATH`, `CONTAINER_HOST`, `CONTAINER_CONNECTION`, `XDG_RUNTIME_DIR` and `REGISTRY_AUTH_FILE`. It reaches the engine they name. The image credentials are the host's too: Docker's `config.json` and credential helpers, Podman's `auth.json`.

## Run, start, exec

Three sentences drive containers:

- **`container "{string}" is run from the image "{string}"`**, with an optional `with the arguments ["…"]`, is `run --rm --pull=always --quiet`: the container runs to completion, and its exit code, output and error output become the scenario's last result, which `the exit code should be {int}` and the output sentences read.
- **`container "{string}" is started from the image "{string}"`** is `run -d --pull=always --quiet`. The container is labelled `sauron.scenario=<id>` and named `sauron-<id>-<alias>`.
- **`container "{string}" runs ["…"]`** is `exec` in a started container. An alias that was not started fails the step, naming it.

## Pulled each time, isolated, removed

- **Pulled each time:** every run and start pulls its image (`--pull=always`), and `--quiet` keeps the pull's progress out of the error output.
- **No host environment:** a container gets none of the host's environment. Only the provider's CLI receives the engine variables above.
- **Removed:** every container a scenario started is removed (`rm -f -v`) when the scenario ends, passed or failed. A container that is run, not started, is removed when it exits.
