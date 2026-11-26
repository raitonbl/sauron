+++
title = "Components"
description = "One plugin, zoomed: a CI workflow acts on an external system, and a plugin gives the Sauron CLI the sentences that check the side effects of that action."
weight = 3

[extra]
kind = "view"
audience = ["product-owner", "operator", "developer", "plugin-author", "security"]
level = "overview"
view = "c3"
diagram = "c3-plugin"
+++

{{ <diagram src="c3-plugin" alt="Inside the Sauron boundary, the Sauron CLI and a Sauron plugin. The CLI starts and follows the CI workflow of a scenario on the CI Workflow Engine, and the workflow acts on an external system. The CLI starts the plugin, reads its sentences and its settings schema, configures it with the checked settings and calls the operation behind a step; the plugin reads, with its own client, the side effects its sentences check on the external system, and returns each result and sends its spans and log lines to the CLI." /> }}

{% <takeaways> %}
- A plugin adds sentences that check an external system a CI workflow acts on; a plugin checks, it does not act.
- The CLI starts the workflow; the plugin checks what the workflow left on the external system.
- The plugin declares its sentences and the schema of its settings; the CLI checks the settings before it sends them.
{% </takeaways> %}

## Legend

The dashed box is the Sauron boundary of [Containers](@/architecture/containers.md). An arrow reads from its tail to its head, with the technology in brackets. This view defines no element of its own: each box is an element of a view above, and its row links to the table that defines it.

## Elements

| Element | Defined in | Its part here |
|---|---|---|
| {{ <ref id="ctr.cli" /> }} | [Containers](@/architecture/containers.md) | Runs the scenario: starts the CI workflow, then runs the step a plugin's sentence matches |
| {{ <ref id="ctr.plugin" /> }} | [Containers](@/architecture/containers.md) | Carries out that step against the external system |
| {{ <ref id="ctx.ciengine" /> }} | [System context](@/architecture/context.md) | Runs the CI workflow |
| {{ <ref id="ctx.external" /> }} | [System context](@/architecture/context.md) | What the workflow acts on and the plugin checks |

## Relationships

| From | To | What | How |
|---|---|---|---|
| {{ <ref id="ctr.cli" /> }} | {{ <ref id="ctx.ciengine" /> }} | Starts and follows the CI workflow of a scenario | HTTP |
| {{ <ref id="ctx.ciengine" /> }} | {{ <ref id="ctx.external" /> }} | The workflow acts on | the CI's doing |
| {{ <ref id="ctr.cli" /> }} | {{ <ref id="ctr.plugin" /> }} | Starts; reads its sentences and settings schema; configures with the checked settings; calls the operation behind a step | go-plugin, gRPC |
| {{ <ref id="ctr.plugin" /> }} | {{ <ref id="ctx.external" /> }} | Reads the side effects its sentences check | the plugin's own client |
| {{ <ref id="ctr.plugin" /> }} | {{ <ref id="ctr.cli" /> }} | Returns each result; sends its spans and log lines to | gRPC, OTLP on the broker, stderr |

## Notes

**The CI's doing.** The workflow acting on the external system is what the CI does; Sauron only observes it, through the plugin.

**The plugin's own client.** How a plugin reaches the external system is the plugin author's code: Sauron gives it no client of its own and passes it none of Sauron's environment. What it needs, an address or a token, reaches it as a setting.

**Sentences and settings.** The plugin declares, before it gets any setting, its sentences and the schema of its settings: each attribute's type, whether it is required, and whether it is sensitive. `validate` and `run` check the configuration's settings against that schema and take the scalar ones from `SAURON_PLUGIN_<NAME>_<PATH>` variables; a sensitive attribute comes only from such a variable, and its value is masked in every output. Only `run` sends the plugin its resolved settings, with `Configure`.

**A step.** A plugin's sentence is always a `Then` step: a plugin checks, it does not act. The CLI sends the plugin the operation, the step's values and the scenario's state and files; the plugin returns the changes to apply and an error, which fails the step.

{% <deep title="Where this comes from"> %}
The CLI README's [Plugins](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#plugins-internalintegrationplugin) and [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration); the SDK README's [Packages](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#packages) and [Protocol](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#protocol).
{% </deep> %}

## Zoom

- [A plugin call](@/architecture/runtime/a-plugin-call.md) follows a plugin from its launch to a step that calls it.
- For contributors: the CLI's side in the code map's [CLI plugin host](@/quality/code-map/plugin-host.md), the plugin's in [plugin SDK](@/quality/code-map/plugin-sdk.md).
