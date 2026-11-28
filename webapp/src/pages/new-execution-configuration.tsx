import { type JSX, useId } from "react";
import type { Info } from "../api/types";
import { filesSummary, type WizardAction, type WizardState } from "../state/wizard";
import { NewExecutionField } from "./new-execution-field";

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
  const parameters = state.parameters.filter((p) => p.key !== "");
  return (
    <div className="wizard-body">
      <h3 className="wizard-section-title">Configuration</h3>
      <NewExecutionField
        label="Maximum concurrency"
        hint="Scenarios that may run at the same time"
        errors={state.fieldErrors.maximumConcurrency}
        input={(props) => (
          <input
            {...props}
            type="number"
            className="input wizard-number"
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
        )}
      />
      <section className="wizard-review" aria-labelledby={summaryId}>
        <h3 id={summaryId} className="wizard-section-title">
          Summary
        </h3>
        <dl className="wizard-facts">
          <dt>Name</dt>
          <dd>{state.name}</dd>
          <dt>Collection</dt>
          <dd className="wizard-mono">{state.path}</dd>
          <dt>Report</dt>
          <dd className="wizard-mono">{state.reportDirectory}</dd>
          {state.validation !== undefined && (
            <>
              <dt>Files</dt>
              <dd>{filesSummary(state.validation)}</dd>
            </>
          )}
          {parameters.length > 0 && (
            <>
              <dt>Parameters</dt>
              <dd className="wizard-mono">
                {parameters.map((p) => (
                  <span key={p.key} className="wizard-parameter-line">
                    {p.key} = {p.value}
                  </span>
                ))}
              </dd>
            </>
          )}
        </dl>
      </section>
    </div>
  );
}
