+++
title = "Logs and traces"
description = "What a run logs and traces: ECS logs on the error output, one trace per scenario, the console exporter for spans, and what is masked."
weight = 8

[extra]
kind = "narrative"
audience = ["operator", "developer"]
level = "detail"
+++

A run tells you what it did in two ways: log lines and traces. Both go to the report folder, and both can be read as the run goes.

{% <takeaways> %}
- Logs are ECS JSON on the error output and, in a run, in the report's `logs.jsonl` files; the output stays the command's own.
- A run records one trace per scenario; spans go to the report's files, and to the error output when you ask.
- The configuration's credentials read `***` in every output, and so does a sensitive plugin setting in `run` and `validate`, within the limits below.
{% </takeaways> %}

## What you need

A run, and the report folder it writes. The files are described in [Reading the report](@/use/report-directory.md).

## The logs

Log lines are ECS JSON on the error output, each tagged with `service.name` and `service.version`; the standard output is the command's output. You choose the level with `log.level` (`info` by default), or with the environment variable `SAURON_LOG_LEVEL`. At `debug`, every HTTP request logs a line with its method, its URL without credentials or query, its status and its duration.

`run` also writes the same lines, masked, to the report. A line with a trace id goes to its scenario's `logs.jsonl`, any other to the run's. The files open when the run starts, so a line written before, such as a plugin's start-up, reaches only the error output. A plugin's own log lines, written through the SDK, are written with Sauron's, so they carry the same masking and the same routing.

## The traces

Only `run` records traces; `validate` and `vocabulary` record none. A run has one root span named `sauron run`, with `discover` and `parse` under it. Each scenario has a trace of its own, linked to the command's span, with a span for the scenario and one for each step. The HTTP requests and calls to a plugin that a step makes nest under it. A plugin continues the trace and sends its spans back, so they share the scenario's trace id. Why a run has one trace per scenario, each span and log line filed by its trace id: {{ <ref id="ADR-0013" /> }}.

Every span is written to the report's `traces.jsonl` files, a scenario's spans to its folder and the others to the run's. To see them as the run goes, ask for the console exporter, which writes the same OTLP JSON Lines to the error output:

```sh
OTEL_TRACES_EXPORTER=console sauron run --config sauron.yaml --parameter project=group/x --parameter version=1.4.0 smoke report
```

Sauron exports no span over the network, so it reads none of OpenTelemetry's endpoint, header or protocol variables. Any other value of `OTEL_TRACES_EXPORTER` is ignored, with no error: the spans go to the files only. The sampler variables are ignored too, and every span is recorded. Why no span leaves the host and these variables are ignored: {{ <ref id="ADR-0024" /> }}.

## What is masked

Every output carries the configuration's credentials as `***`: the repository's token, the proxy's password, each engine's token, and each HTTP server's password, token and header value. In `run` and `validate`, so does the value of each plugin setting its schema declares sensitive, from the moment the plugins start; `vocabulary` adds none. This covers log lines, spans, the error a command prints and the report's files. A span's URL loses its query. A plugin's other settings are not masked. A number in a plugin's log lines or in a span attribute is masked only when it holds a secret in Go's shortest decimal form, such as `1234567`: one given in another form, such as `1234567.0`, and one the plugin formats into text itself are not. The control that does it is {{ <ref id="CTL-001" /> }}; its Limits say what the mask leaves out.

## What you get

Readable logs on the error output and a trace for each scenario in its folder, both masked as above.

{% <deep title="Exact rules"> %}
The CLI README holds every rule, including how numbers are compared with secrets: [Telemetry](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#telemetry), and [Report directory](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#report-directory).
{% </deep> %}
