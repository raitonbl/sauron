+++
title = "Report and telemetry"
description = "Where a run leaves the outcome of each scenario, the files of its report directory, and what it logs, traces and masks."
weight = 6
aliases = ["use/report-directory/", "use/telemetry/"]

[extra]
kind = "narrative"
audience = ["operator", "developer"]
level = "reference"
+++

Where a run leaves the outcome of each scenario, and what it logs, traces and masks: a folder per scenario, the files in it, and the one file a script reads.

`sauron run` writes everything it knows about a run into a folder. What it prints is for people; the folder is for a script, and for you when a scenario did not pass and you want to know where it stopped. A run also tells you what it did in two ways, log lines and traces, and both go to the report folder and can be read as the run goes. The [Containers overview](@/architecture/containers/overview.md#report-directory) shows who writes the folder and who reads it.

{% <devlab.callout type="tip" title="Takeaways"> %}
- A script reads the run's `overview.yaml`: its verdict and every scenario's outcome; each scenario has a folder of its own.
- Logs are ECS JSON on the error output and in the report's `logs.jsonl` files, and a run records one trace per scenario in its `traces.jsonl` files.
- Nothing that may be secret is written: the configuration's credentials read `***` in every output, within the limits below.
{% </devlab.callout> %}

## What you need

A run, and a report folder that does not exist yet or is empty. The report folder is the second argument:

```sh
sauron run --config sauron.yaml --parameter project=group/x --parameter version=1.4.0 smoke report
```

Each run needs a report folder of its own, since a folder that is not empty is refused.

## Finding a scenario's outcome

1. Open the run's `overview.yaml`. It starts with `apiVersion: sauron.delfimarime.github.io/v1alpha1` and `kind: RunReport`. Its `status` is `running` until the run ends, then `finished`, and its `verdict` is written once it has: `failed` when a scenario did not pass, the run failed or a report file could not be written, `passed` otherwise.
2. In the same file, find the scenario in the list of every scenario, in the order written. Each has its feature file and line, group, folder, outcome and reason.
3. Open that folder. `bdd.txt` shows the scenario as written, each step that ran with its status and duration, then its table or doc string and its error, then the outcome. `Setup` marks a scenario that failed or errored before any step ran, and `Cleanup` one that failed or errored after its last step passed.
4. For more, read the scenario's `overview.yaml` (`kind: ScenarioReport`): its steps, its trace id and where it ran in the engine: the branch and the commit, the merge request with its id and URL, and every workflow run it started or found, each with its id and URL.

## Report directory {#report-directory}

`run` writes its report to `<report-dir>`, its second argument: a folder that does not exist is made, with its parents, and one that is not empty, or an empty `<report-dir>`, is refused before anything runs. The files are rewritten as the run goes, so a run that stops leaves what it reached.

```text
<report-dir>/
├── overview.yaml                     RunReport
├── traces.jsonl                      the spans of no scenario's trace
├── logs.jsonl                        the log lines of no scenario's trace
└── [<book>/]<feature>/<scenario>/
    ├── overview.yaml                 ScenarioReport
    ├── bdd.txt
    ├── traces.jsonl                  the spans of the scenario's trace
    └── logs.jsonl                    the log lines of the scenario's trace
```

- **`overview.yaml`** (`apiVersion: sauron.delfimarime.github.io/v1alpha1`, `kind: RunReport`): the run's id, the CLI's version and commit, `status` (`running` until the run ends, then `finished`), `drained` and `drainedAt`, the `verdict` once it finished (`failed` when a scenario did not pass, the run failed or a report file could not be written, `passed` otherwise), the run's error (a report file that could not be written included), its times, the configuration without its secrets, the plugins (name and file), the totals, and every scenario in the order written with its feature file and line, group, folder, outcome and reason. This is what a script reads; the output is for people.
- **A scenario's `overview.yaml`** (`kind: ScenarioReport`): its name, feature file and line, tags, group, `status` (`pending`, `waiting`, `running`, `finished`), outcome, reason (`undefined`, `timed-out`, `no-steps`, `cancelled`, `drained`; an undefined or pending step, or a setup error, errors the scenario), error (when it failed or errored), when it waited, started and finished, its duration and trace id, where it ran in the engine, and each step with its keyword as written, its text, status, duration and error. Where it ran is each key left out until a step learns it: `branch`, `commit`, `mergeRequest` (`id`, `url`), `gitEvent` (`push` or `merge_request`) and `gitEventAt`, and `workflows:`, every run the scenario started or found, in order, each `{id, url}`. They are written as soon as a step changes them, and again when it ends, so a run's URL is there while the step that found it still waits on it. Times are UTC.
- **`bdd.txt`**: the scenario as written, each step that ran with its status and duration, then its table or doc string and its error; `Setup` when the scenario failed or errored before any step ran, whether or not it started (its steps are then all skipped), `Cleanup` when it failed or errored after its last step passed; then the outcome.
- **`traces.jsonl`**: OTLP JSON Lines, one span per line with its resource and scope, ids in hex, as a collector reads them (see [Telemetry](@/use/report-and-telemetry.md#telemetry)). A scenario's file holds the spans of its trace, its plugins' among them, from its start to its end; the root's holds the others: the command's span, `discover`, `parse`, and whatever ended before the run started (the plugins' launch). Each line is written as its span ends.
- **`logs.jsonl`**: the log lines as on stderr, ECS JSON Lines, at `log.level`, with the secrets masked as `***` (see [Telemetry](@/use/report-and-telemetry.md#telemetry)). A scenario's file holds the lines that carry its `trace.id`, the root's the others; the lines logged before the run's file opens are not written (see [Telemetry](@/use/report-and-telemetry.md#telemetry)).
- **The folders** are named after the feature file, without `.feature`, and the scenario, whose name has every run of characters other than letters, digits, `-`, `_` and `.` turned into one `-`, is cut to 100 bytes and loses a `-` or `.` at either end (`scenario` when nothing is left). A folder whose path is another's, letter case aside (another row of an outline whose name has no placeholder, say), gets `[2]`, then `[3]` and so on, in the order written.
- **Nothing that may be secret is written:** no parameter, not even its name; the configuration without tokens, passwords or plugin settings; errors, and the spans' names, status, attributes, events and links, with the secrets masked as `***` (see [Telemetry](@/use/report-and-telemetry.md#telemetry)); a span's `url.full` without its query.
- **A file that cannot be written fails the run**, once it ran, and changes no scenario's outcome.

## Logs and traces {#logs-and-traces}

What a run logs and traces: ECS logs on the error output, one trace per scenario, the console exporter for spans, and what is masked.

### The logs

You choose the level with `log.level` (`info` by default), or with the environment variable `SAURON_LOG_LEVEL`. What a line holds, where it is written and how a plugin's lines join Sauron's are under **Logs** in [Telemetry](@/use/report-and-telemetry.md#telemetry).

### The traces

What `run` traces and where each span is written are under **Traces** and **Spans** in [Telemetry](@/use/report-and-telemetry.md#telemetry). To see the spans as the run goes, ask for the console exporter, which writes the same OTLP JSON Lines to the error output:

```sh
OTEL_TRACES_EXPORTER=console sauron run --config sauron.yaml --parameter project=group/x --parameter version=1.4.0 smoke report
```

Why a run has one trace per scenario, each span and log line filed by its trace id: {{ <ref id="ADR-0013" /> }}. Why no span leaves the host and Sauron ignores OpenTelemetry's exporter and sampler variables: {{ <ref id="ADR-0024" /> }}.

### What is masked {#what-is-masked}

The **What is masked** item of [Telemetry](@/use/report-and-telemetry.md#telemetry) lists what every output carries as `***`. The control that does it is {{ <ref id="CTL-001" /> }}; its Limits say what the mask leaves out.

## Telemetry {#telemetry}

**Logs**
- ECS JSON on stderr; stdout is the command's output.
- Tagged with `service.name` and `service.version`.
- `run` also writes the same lines, at `log.level` and masked, to the report's `logs.jsonl` files (see [Report directory](@/use/report-and-telemetry.md#report-directory)): a line with a `trace.id` to its scenario's, any other to the run's. The files open when the run starts, so a line written before, such as a plugin's start-up, reaches only the error output.
- **What is masked:** the configuration's credentials (the repository's token, the proxy's password, each engine's token, each `http.servers` password, token and header value) are replaced by `***`, and so is every secret added to the command's mask while it runs, in every output from then on: in `run` and `validate`, the value of each sensitive plugin setting, added when the plugins start, before any is configured (see [`plugins`](@/use/configuration.md#configuration)). A plugin's other settings are not masked. A number in a plugin's log lines and in any span attribute is compared with the secrets as Go's shortest decimal form without an exponent (`1234567`, `2.5`): when that text holds a secret, it is written as its masked text, so a sensitive number setting reads `***` when its variable gave it in that same form. A number given in another form (`001234567`, `1234567.0`, a value above 2^53) is not masked when the plugin sends it as a number, and neither is a number the plugin formats into text itself (`fmt.Sprint` writes 1234567 as `1.234567e+06`).
- What the console shows is masked on stderr as the report's files are: its log lines and its spans carry the secrets as `***`, and its spans are OTLP JSON Lines, as in `traces.jsonl`.
- The error a command prints (`Error: ...`) is masked too: `app.Execute` masks the error it returns with the command's mask, so `run`, `validate` and `vocabulary` print no secret once the configuration is loaded. `validate`'s line for each file (`invalid  <file>: <error>`) is masked as well.
- At debug, every HTTP request logs a line: `http.request.method`, `url.full` (without credentials or query), `http.response.status_code` (the error instead, when no response came), `event.duration`, and the trace.
- A plugin's log lines, which its operations write with `extension.Logger(ctx)` (see the SDK's [Packages](@/use/extend/building-a-plugin.md#packages)), are written with Sauron's own: at `log.level`, masked, and, in `run`, in the `logs.jsonl` of the scenario whose `trace.id` they carry. A line with no trace id (a panic) goes to the run's; the lines of the plugin's start-up come before the run and reach only the error output. Once the plugin serves, Sauron discards anything else the plugin writes to its error output: only `extension.Logger` still reaches Sauron.

**Traces** are OpenTelemetry, and only `run` records them: `validate` and `vocabulary` record none and read no `OTEL_*`. `run` writes every span to the report's `traces.jsonl` files (see [Report directory](@/use/report-and-telemetry.md#report-directory)), and also writes it to stderr when `OTEL_TRACES_EXPORTER` is `console`: OTLP JSON Lines, one span per line, masked as the files are, written as log lines are, so above the live table. Sauron exports no span over the network, so it reads none of OpenTelemetry's exporter endpoint, header or protocol variables. Any other value of `OTEL_TRACES_EXPORTER` (`otlp`, `none`, an unknown name) is ignored, with no error and no warning: the spans go to the files only. Every span is recorded: `OTEL_TRACES_SAMPLER` and `OTEL_TRACES_SAMPLER_ARG` are ignored.

**Spans:** `run` is one root span named by its path (`sauron run`). Nested under it:
- `discover`;
- `parse`, per file.

The plugins start before that span: each gRPC call of their start (their sentences and settings schema, `Configure`) is a trace of its own, held and written to the run's `traces.jsonl` when the run starts.

`sauron run` also records one trace per scenario, linked to the command's span, so a scenario's spans, its plugins' and its cleanup's among them, share a trace id that `ScenarioStarted` carries. Under the scenario's span (`scenario <name>`) each step has a span (`step <text>`), never nested in the previous step's; the HTTP requests and gRPC calls of a step and of the cleanup nest under them. The scenario's span ends after its cleanup. A scenario that never started has none.

Plugins receive none of Sauron's environment, `OTEL_*` included. They continue the trace from each call's `traceparent` and send their spans back to Sauron, which records them with its own (see [Plugins](@/architecture/containers/sauron-cli/hosting-plugins.md)).
