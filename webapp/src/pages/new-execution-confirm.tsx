import { type JSX, useId } from "react";
import type { Info } from "../api/types";
import { filesCount, parameterValue, type WizardState } from "../state/wizard";

interface NewExecutionConfirmProps {
  state: WizardState;
  info: Info;
}

export function NewExecutionConfirm({ state, info }: NewExecutionConfirmProps): JSX.Element {
  const id = useId();
  const scanned = state.scanned ?? [];
  return (
    <section className="wizard-review" aria-labelledby={id}>
      <h2 id={id} className="wizard-section-title">
        Summary
      </h2>
      <dl className="wizard-facts">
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
        {state.tags.length > 0 && (
          <div>
            <dt>Tags</dt>
            <dd>
              <ul aria-label="Tags" className="tag-list">
                {state.tags.map((t) => (
                  <li key={t} className="tag">
                    {t}
                  </li>
                ))}
              </ul>
            </dd>
          </div>
        )}
        <div>
          <dt>Collection</dt>
          <dd className="wizard-mono">{state.collection}</dd>
        </div>
        {state.validation !== undefined && (
          <div>
            <dt>Files</dt>
            <dd>
              {filesCount(state.validation)}{" "}
              <span className="wizard-status-badge">{state.validation.state}</span>
            </dd>
          </div>
        )}
        {scanned.length > 0 && (
          <div>
            <dt>Parameters</dt>
            <dd className="wizard-mono">
              {scanned.map((p) => (
                <span key={p.name} className="wizard-parameter-line">
                  {p.name} = {parameterValue(state, p.name)}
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
