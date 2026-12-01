+++
title = "Telemetry"
description = "What a run logs and traces: ECS logs on the error output, one trace per scenario, the console exporter for spans, and what is masked."
weight = 70

[extra]
kind = "reference"
audience = ["operator", "developer"]
+++

A run also tells you what it did in two ways, log lines and traces, and both go to the report folder and can be read as the run goes.

## Logs and traces {#logs-and-traces}

### The logs

You choose the level with `log.level` (`info` by default), or with the environment variable `SAURON_LOG_LEVEL`. What a line holds, where it is written and how a plugin's lines join Sauron's are under [Logs](#logs).

### The traces

What `run` traces and where each span is written are under [Traces](#traces) and [Spans](#spans). To see the spans as the run goes, ask for the console exporter, which writes the same OTLP JSON Lines to the error output:

```sh
OTEL_TRACES_EXPORTER=console sauron run --config sauron.yaml --parameter project=group/x --parameter version=1.4.0 smoke report
```

Why a run has one trace per scenario, each span and log line filed by its trace id: {{ <ref id="ADR-0013" /> }}. Why no span leaves the host and Sauron ignores OpenTelemetry's exporter and sampler variables: {{ <ref id="ADR-0024" /> }}.

## Logs {#logs}

- ECS JSON on stderr; stdout is the command's output.
- Tagged with `service.name` and `service.version`.
- `run` also writes the same lines, at `log.level` and masked, to the report's `logs.jsonl` files (see [Report directory](@/reference/report-directory.md)): a line with a `trace.id` to its scenario's, any other to the run's. The files open when the run starts, so a line written before, such as a plugin's start-up, reaches only the error output.
- At debug, every HTTP request logs a line: `http.request.method`, `url.full` (without credentials or query), `http.response.status_code` (the error instead, when no response came), `event.duration`, and the trace.
- A plugin's log lines, which its operations write with `extension.Logger(ctx)` (see the SDK's [Packages](@/reference/plugin-sdk.md#packages)), are written with Sauron's own: at `log.level`, masked, and, in `run`, in the `logs.jsonl` of the scenario whose `trace.id` they carry. A line with no trace id (a panic) goes to the run's; the lines of the plugin's start-up come before the run and reach only the error output. Once the plugin serves, Sauron discards anything else the plugin writes to its error output: only `extension.Logger` still reaches Sauron.

### What is masked {#what-is-masked}

- The configuration's credentials (the repository's token, the proxy's password, each engine's token, each `http.servers` password, token and header value) are replaced by `***`, and so is every secret added to the command's mask while it runs, in every output from then on: in `run` and `validate`, the value of each sensitive plugin setting, added when the plugins start, before any is configured (see [`plugins`](@/reference/configuration.md#plugins)). A plugin's other settings are not masked. A number in a plugin's log lines and in any span attribute is compared with the secrets as Go's shortest decimal form without an exponent (`1234567`, `2.5`): when that text holds a secret, it is written as its masked text, so a sensitive number setting reads `***` when its variable gave it in that same form. A number given in another form (`001234567`, `1234567.0`, a value above 2^53) is not masked when the plugin sends it as a number, and neither is a number the plugin formats into text itself (`fmt.Sprint` writes 1234567 as `1.234567e+06`).
- What the console shows is masked on stderr as the report's files are: its log lines and its spans carry the secrets as `***`, and its spans are OTLP JSON Lines, as in `traces.jsonl`.
- The error a command prints (`Error: ...`) is masked too: each command masks the error it returns with its mask, so `run`, `validate` and the vocabulary commands print no secret once the configuration is loaded. `validate`'s line for each problem is masked as well (see [`sauron validate`](@/reference/commands.md#sauron-validate)).

The control that does it is {{ <ref id="CTL-001" /> }}; its Limits say what the mask leaves out.

## Traces {#traces}

Traces are OpenTelemetry, and only `run` records them: `validate` and the vocabulary commands record none and read no `OTEL_*`. `run` writes every span to the report's `traces.jsonl` files (see [Report directory](@/reference/report-directory.md)), and also writes it to stderr when `OTEL_TRACES_EXPORTER` is `console`: OTLP JSON Lines, one span per line, masked as the files are, written as log lines are. Sauron exports no span over the network, so it reads none of OpenTelemetry's exporter endpoint, header or protocol variables. Any other value of `OTEL_TRACES_EXPORTER` (`otlp`, `none`, an unknown name) is ignored, with no error and no warning: the spans go to the files only. Every span is recorded: `OTEL_TRACES_SAMPLER` and `OTEL_TRACES_SAMPLER_ARG` are ignored.

## Spans {#spans}

`run` is one root span named by its path (`sauron run`). Nested under it:

- `discover`;
- `parse`, per file.

The plugins start before that span: each gRPC call of their start (their sentences and settings schema, `Configure`) is a trace of its own, held and written to the run's `traces.jsonl` when the run starts.

`sauron run` also records one trace per scenario, linked to the command's span, so a scenario's spans, its plugins' and its cleanup's among them, share a trace id that `ScenarioStartedEvent` carries. Under the scenario's span (`scenario <name>`) each step has a span (`step <text>`), never nested in the previous step's; the HTTP requests and gRPC calls of a step and of the cleanup nest under them. The scenario's span ends after its cleanup. A scenario that never started has none.

Plugins receive none of Sauron's environment, `OTEL_*` included. They continue the trace from each call's `traceparent` and send their spans back to Sauron, which records them with its own (see [Plugins](@/concepts/architecture/sauron-cli/hosting-plugins.md)).
