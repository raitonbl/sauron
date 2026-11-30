import { type JSX, useId } from "react";
import type { Info } from "../api/types";
import { filesSummary, type WizardAction, type WizardState } from "../state/wizard";

interface NewExecutionConfigurationProps {
  state: WizardState;
  info: Info;
  dispatch: (action: WizardAction) => void;
}

export function NewExecutionConfiguration({
  state,
  info,
  dispatch,
}: NewExecutionConfigurationProps): JSX.Element {
  const summaryId = useId();
  const concurrencyId = useId();
  const errors = state.fieldErrors.maximumConcurrency ?? [];
  const parameters = state.parameters.filter((p) => p.key !== "");
  return (
    <div className="wizard-body">
      <fieldset className="wizard-parameters">
        <legend className="wizard-legend">Configuration</legend>
        <div className="field">
          <div className="wizard-setting">
            <label htmlFor={concurrencyId} className="wizard-setting-label">
              <span id={`${concurrencyId}-label`}>Maximum concurrency</span>
              <span id={`${concurrencyId}-hint`} className="wizard-setting-hint">
                Scenarios that may run at the same time
              </span>
            </label>
            <input
              id={concurrencyId}
              aria-labelledby={`${concurrencyId}-label`}
              aria-describedby={[
                `${concurrencyId}-hint`,
                errors.length > 0 ? `${concurrencyId}-error` : "",
              ]
                .filter((s) => s !== "")
                .join(" ")}
              aria-invalid={errors.length > 0 ? true : undefined}
              type="number"
              className="input input-mono wizard-number"
              required
              min={1}
              max={info.maximumConcurrency}
              step={1}
              value={Number.isNaN(state.maximumConcurrency) ? "" : state.maximumConcurrency}
              onChange={(e) =>
                dispatch({
                  type: "concurrency",
                  value: e.target.value === "" ? Number.NaN : Number(e.target.value),
                })
              }
            />
          </div>
          {errors.length > 0 && (
            <ul id={`${concurrencyId}-error`} className="field-errors">
              {errors.map((e) => (
                <li key={e}>{e}</li>
              ))}
            </ul>
          )}
        </div>
      </fieldset>
      <section className="wizard-review" aria-labelledby={summaryId}>
        <h3 id={summaryId} className="wizard-section-title">
          Summary
        </h3>
        <dl className="wizard-facts">
          <div>
            <dt>Name</dt>
            <dd>{state.name}</dd>
          </div>
          <div>
            <dt>Collection</dt>
            <dd className="wizard-mono">{state.collection}</dd>
          </div>
          <div>
            <dt>Report</dt>
            <dd className="wizard-mono">{state.reportDirectory}</dd>
          </div>
          {state.validation !== undefined && (
            <div>
              <dt>Files</dt>
              <dd>{filesSummary(state.validation)}</dd>
            </div>
          )}
          {parameters.length > 0 && (
            <div>
              <dt>Parameters</dt>
              <dd className="wizard-mono">
                {parameters.map((p) => (
                  <span key={p.key} className="wizard-parameter-line">
                    {p.key} = {p.value}
                  </span>
                ))}
              </dd>
            </div>
          )}
        </dl>
      </section>
    </div>
  );
}
