import { type JSX, useId } from "react";
import type { Info, Project } from "../api/types";
import { sourceText } from "../lib/project";
import { selectionText } from "../state/files";
import { parameterValue, type WizardState } from "../state/wizard";

interface NewExecutionConfirmProps {
  project: Project;
  state: WizardState;
  info: Info;
}

export function NewExecutionConfirm({
  project,
  state,
  info,
}: NewExecutionConfirmProps): JSX.Element {
  const id = useId();
  const scanned = state.scanned ?? [];
  return (
    <section className="wizard-review" aria-labelledby={id}>
      <h2 id={id} className="wizard-section-title">
        Summary
      </h2>
      <dl className="wizard-facts">
        <div>
          <dt>Project</dt>
          <dd className="wizard-mono">{project.name}</dd>
        </div>
        <div>
          <dt>Source</dt>
          <dd>
            <span className="wizard-mono">{sourceText(project)}</span>
            {state.commit !== undefined && (
              <>
                {" "}
                At commit <code title={state.commit}>{state.commit.slice(0, 7)}</code>, fetched when
                this execution was opened.
              </>
            )}
          </dd>
        </div>
        <div>
          <dt>Name</dt>
          <dd>{state.name}</dd>
        </div>
        {state.description.trim() !== "" && (
          <div>
            <dt>Description</dt>
            <dd>{state.description.trim()}</dd>
          </div>
        )}
        {state.validation !== undefined && (
          <div>
            <dt>Scope</dt>
            <dd>{selectionText(state.selection, state.validation)}</dd>
          </div>
        )}
        {scanned.length > 0 && (
          <div>
            <dt>Parameters</dt>
            <dd className="wizard-mono">
              {scanned.map((p) => (
                <span key={p.name} className="wizard-parameter-line">
                  {parameterValue(state, p.name).trim() === "" ? (
                    <>
                      {p.name} <span className="muted">: each scenario's own value</span>
                    </>
                  ) : (
                    `${p.name} = ${parameterValue(state, p.name)}`
                  )}
                </span>
              ))}
            </dd>
          </div>
        )}
        <div>
          <dt>Maximum concurrency</dt>
          <dd>
            <span className="wizard-mono">{state.maximumConcurrency}</span>{" "}
            <span className="muted">of {info.maximumConcurrency} allowed</span>
          </dd>
        </div>
      </dl>
    </section>
  );
}
