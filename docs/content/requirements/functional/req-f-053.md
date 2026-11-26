+++
title = "Containers through Docker or Podman"
description = "The CLI shall run containers with the container runtime that `registries.container.provider` names, `docker` (the default) or `podman`, refusing any other value at load."
weight = 53

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-053"
area = "programs"
priority = "unset"
status = "implemented"
+++

Container sentences use the runtime installed where Sauron runs. Its command line gets the engine variables the host sets, such as `DOCKER_HOST`, and image credentials are the host's.

## Acceptance

- Given a provider other than `docker` or `podman`, when a command loads the configuration, then it fails.

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration).
{% </deep> %}
