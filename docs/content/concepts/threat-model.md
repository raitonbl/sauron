+++
title = "Threat model"
description = "Every threat to Sauron in one table: the trust boundary its flow crosses, its STRIDE category and how far the controls answer it."
weight = 70

[extra]
kind = "concept"
audience = ["security", "developer", "operator"]
listing = "threats"
+++

Each row of the table below is one threat, and its title opens the threat in [Threats](@/specification/security/threats.md), which says how it could happen, what is exposed, how it is mitigated and what remains.

- **Boundary** is the trust boundary the threat's flow crosses, TB-1 to TB-5, as [Trust boundaries](@/concepts/threat-model.md#trust-boundaries) describes them.
- **STRIDE** is the kind of harm: S spoofing, T tampering, R repudiation, I information disclosure, D denial of service, E elevation of privilege. A threat may have more than one.
- **Status** says how far the controls answer the threat: mitigated, partially mitigated when something remains, or an accepted gap when no control answers it. [Known gaps](@/specification/security/known-gaps.md) lists what remains of each threat and every accepted gap.

The threats are not rated: no threat has a likelihood or an impact.

## Assumptions and scope

These are trusted:

- **The scenario author**, to write any Gherkin, and to name the registries, the URLs to download and the commands to run.
- **The plugin author.** The operator chooses which plugins to declare.
- **The configuration file**, as a whole, `plugins`, `http.servers` and `registries` included.
- **The container engine the host names** with `DOCKER_HOST`, `DOCKER_CONTEXT`, `CONTAINER_HOST` or `CONTAINER_CONNECTION`: it is the operator's choice.
- **The registry a scenario names**, and the token service that registry's challenge names, with the host's image credential: {{ <ref id="THR-008" /> }}, an accepted gap.
- **What is piped into a `sauron` command**, which holds no secret: {{ <ref id="THR-009" /> }}, an accepted gap.
- **Every account and program on the computer that runs the web app**, which can use its API as the user who started it: {{ <ref id="THR-010" /> }}, an accepted gap.

Out of scope for release 1:

- the host's operating system;
- the CI engines and the Git hosts themselves;
- the network between the host and them.

## Trust boundaries {#trust-boundaries}

The five places where data crosses between the sauron process and what it does not control: the operator's host, the plugins, the Git hosts and engines, downloaded content and the outputs.

This view shows the `sauron` process and the five trust boundaries around it, where data enters or leaves the process from something it does not control. The sections below say, per boundary, what crosses it, in which direction, and the threats that name it, which [The threats](@/concepts/threat-model.md#the-threats) lists with their status. [Known gaps](@/specification/security/known-gaps.md) lists what the controls leave open.

{{ <diagram src="sec-trust-boundaries" alt="The Sauron CLI at the centre, with five trust boundaries around it. Above it, in the operator's host and inputs, the operator gives it the configuration, flags, variables, signals and the host's credential files, and the scenario author its feature files; in the Git hosts and engines, the CLI changes the repository on the Git Repository Server and starts and follows its CI with the repository's token, and starts and follows workflows on the standalone CI Workflow Engine with the engine's token. To its right, in the plugin processes, it starts the Sauron plugin and sends it settings and calls over gRPC, and gets back results, spans and log lines. To its left, in the downloaded content, it downloads files and packages from Artifactory and reads image manifests and configs there. Above it, to the right, in the outputs, it writes the report directory, masked; its other output, the web app, is not drawn. Outside the boundaries, below the CLI, it runs containers with the container runtime, which pulls images from Artifactory across the downloaded-content boundary." /> }}

The operator and the scenario author give the CLI its inputs. The CLI starts each plugin and exchanges settings, calls, results, spans and log lines with it over gRPC. Over HTTP it changes the Git repository, starts and follows workflows on the built-in and the standalone engine, downloads files and packages, and reads image manifests and configs. It runs containers with the container runtime, which pulls their images across TB-4, and writes the report directory. The container runtime is Sauron's own container, inside Sauron on the [Overview](@/concepts/architecture/containers.md), so it is drawn outside the boundaries; the images it pulls are TB-4's content. The CLI's other output, the web app that TB-5 names, is left out of the drawing. In TB-3 the CI Workflow Engine is the standalone engine, Argo Workflows, though its box keeps the label of System context, where the role also covers GitHub Actions and GitLab CI, the Git host's own engines.

What the CI does lies beyond the boundaries, and Sauron only observes it: the engines run the project's workflows and publish what they build to the registries.

| Element | Type | Role | Details |
|---|---|---|---|
| {{ <ref id="ctr.cli" /> }} | Container | The `sauron` process | Go |
| {{ <ref id="ctx.operator" /> }} | Person | Configures and runs Sauron | The operator's host |
| {{ <ref id="ctx.scenarioauthor" /> }} | Person | Writes the feature files | Gherkin |
| {{ <ref id="ctr.plugin" /> }} | Container | A plugin process | Go, gRPC |
| {{ <ref id="ctr.report" /> }} | Container (folder) | The folder a run writes | YAML, text, JSON Lines |
| {{ <ref id="ctx.gitserver" /> }} | External system | The Git repository a scenario changes, and the Git host's own engine | GitHub, GitLab; GitHub Actions, GitLab CI |
| {{ <ref id="ctx.ciengine" /> }} | External system | The standalone engine | Argo Workflows |
| {{ <ref id="ctx.artifactory" /> }} | External system | Serves files; hosts Maven packages, npm packages and images | HTTP |
| {{ <ref id="ctr.containerruntime" /> }} | Container | Runs the containers a scenario names | Docker or Podman |

### TB-1: the operator's host and inputs {#tb-1}

Inward: the configuration file, `--set`, the `SAURON_` variables and the flags, credentials among them; the feature files and the plugin binaries; the host's credential files (`netrc`, Maven's `settings.xml`, the npm, pnpm and Yarn files, Docker's and Podman's image credentials); the signals that drain, cancel or kill a run.

Which container engine runs a container is an input here too. The container runtime's CLI receives `DOCKER_HOST`, `DOCKER_CONTEXT`, `DOCKER_CONFIG`, `DOCKER_TLS_VERIFY`, `DOCKER_CERT_PATH`, `CONTAINER_HOST`, `CONTAINER_CONNECTION`, `XDG_RUNTIME_DIR` and `REGISTRY_AUTH_FILE` when the host sets them, and reaches the engine they name. Sauron passes them on to that CLI as they are, opens no connection to an engine and holds no credential for one, and reads none of them to reach an engine. Three of them, `DOCKER_CONFIG`, `XDG_RUNTIME_DIR` and `REGISTRY_AUTH_FILE`, are also read in the `sauron` process itself: the image sentences' default keychain reads them to find the host's image credentials, which it sends to the registry an image names ({{ <ref id="THR-008" /> }}).

Threat: {{ <ref id="THR-002" /> }}.

### TB-2: the plugin processes {#tb-2}

Outward: the start, with none of Sauron's environment but with its standard input; in `run`, the plugin's settings; each call's values, files, Git ref and workflow run. Inward: the plugin's sentences and settings schema, each call's response, its spans and its log lines.

Threats: {{ <ref id="THR-004" /> }}, {{ <ref id="THR-009" /> }}.

### TB-3: the Git hosts and engines {#tb-3}

Only in `run`. Outward: the repository's token with the changes a scenario makes, and workflow starts, to the built-in engine with that token and to the Argo Server with the engine's token. Inward: workflows, jobs, statuses, logs and artifacts, which a Git host may serve from another host through a redirect.

Threat: {{ <ref id="THR-003" /> }}, which also covers a server's credential on a redirect of a download.

### TB-4: downloaded content {#tb-4}

Outward: each request's credential, if any, that its server or the host's files give, to the file server, the Maven and npm registries, a container registry and the token service that registry names; to each program a scenario runs, its arguments and the allowlisted environment; to the container runtime's CLI, the image, the arguments and the engine variables of TB-1, which pulls the image with the credential the host keeps for its registry, while a container gets none of the host's environment. Inward: files, Maven and npm packages and image manifests and configs; CI artifacts and the archives a sentence opens; the programs a scenario runs and the images its containers run from.

A container is content of this boundary wherever it runs. A container engine on another host moves where that content executes; nothing crosses there that this boundary and the first do not already carry.

A Git project's repository is content of this boundary too: the host's git clones and fetches it from the URI it is given, with the machine's own credentials, and Sauron does not restrict which URI.

Threats: {{ <ref id="THR-005" /> }}, {{ <ref id="THR-006" /> }}, {{ <ref id="THR-007" /> }}, {{ <ref id="THR-008" /> }}, {{ <ref id="THR-011" /> }}.

### TB-5: the outputs {#tb-5}

Outward: the report directory; on the error output, the log lines, a run's progress, a command's error and, when `OTEL_TRACES_EXPORTER` is `console`, the spans; on the standard output, `run`'s result, `validate`'s lines and the vocabulary document; the {{ <ref id="ctr.webapp" /> }}, which the CLI serves on the loopback interface to the address it prints, with no credential.

Threats: {{ <ref id="THR-001" /> }}, {{ <ref id="THR-010" /> }}.

## The threats
