+++
title = "A step"
description = "One step of a scenario: its events, the binder filling and converting its values inside the State's step scope, the call to a provider, the engine facts it reports and the files it rewrites."
weight = 2

[extra]
kind = "view"
audience = ["developer", "plugin-author"]
level = "detail"
view = "sequence"
diagram = "seq-step"
+++

{{ <diagram src="seq-step" alt="A sequence over time. The execution service sends StepStarted to the monitors and the report directory's files are rewritten. It calls the step function with the step's text values and block. The runtime opens the State's step scope, fills each dynamic value and converts or decodes each value to the method's parameter. If a value does not fill, convert or decode, the step's error names it and the method is not called. Otherwise the runtime invokes the sentence's method on the driver, which calls the API of the Git host or the engine with the scenario's ctx; as soon as the step changes the engine facts, the scenario initializer reports them and the scenario's overview.yaml is rewritten; then an expectation waits until it holds or the ctx is done. The runtime seals the State and returns the step's error, or none; StepFinished is sent and the files are rewritten again." /> }}

{% <takeaways> %}
- The State can be written only while a step runs: the binder opens its step scope and seals it after.
- A value is filled and converted before the method is called; one that fails fails the step, naming it.
- A step that learns a branch, a commit or a workflow run has it in the report before it ends.
{% </takeaways> %}

## What happens

1. **The events.** {{ <ref id="cmp.run.execution" /> }} sends `StepStarted` before the step and `StepFinished` after it, those godog skips after a failure included. Each step has a span of its own under the scenario's span.
2. **The values.** godog calls the step function the binder of {{ <ref id="cmp.int.runtime" /> }} made: it takes only strings and the block. The binder opens the State's step scope, fills each dynamic value through the resolver, then converts each value with `step.Convert` or decodes it with a table decoder. A value that does not convert fails the step as `{placeholder}: …` before the method runs.
3. **The call.** The `Invoker` calls the method the sentence is bound to: a method of the scenario's driver from {{ <ref id="cmp.int.providers" /> }} or of its toolkit, or, for a plugin's sentence, the plugin ([A plugin call](@/architecture/runtime/a-plugin-call.md)). A contract method gets the scenario's ctx as it is and sets no timeout of its own; an expectation from {{ <ref id="cmp.int.lifecycle" /> }} keeps checking until it holds or the ctx is done.
4. **The facts.** When the step changes the branch, the commit, the merge request, the last Git event or the workflow runs, {{ <ref id="cmp.int.initializer" /> }} reports them, between `StepStarted` and `StepFinished`, and the scenario's `overview.yaml` in {{ <ref id="ctr.report" /> }} is rewritten, so a workflow run's URL is there while the step still waits on it.
5. **The end.** The binder seals the State and returns the method's error. A failed step skips the rest of the scenario; the cleanup still runs.

## Notes

**A step no sentence matches** errors its scenario with `ErrNotImplemented`, naming the step. A sentence the configured engine cannot carry out, a Git-only one on Argo Workflows, is bound to fail with the reason.

**The scenario's timeout** bounds every step's ctx; its deadline is lifted before the cleanup runs.

{% <deep title="Where this comes from"> %}
The CLI README's [Integration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#integration-internalintegration) (`runtime` and the initializer), [Contracts](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#contracts-internalintegrationservice) and [Service layer](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#service-layer-internalservice) (the events and the decorators); the files [binder.go](https://github.com/Delfimarime/sauron/blob/main/cli/internal/integration/runtime/binder.go), [state.go](https://github.com/Delfimarime/sauron/blob/main/cli/internal/integration/runtime/state.go) and [initializer.go](https://github.com/Delfimarime/sauron/blob/main/cli/internal/integration/initializer.go).
{% </deep> %}
