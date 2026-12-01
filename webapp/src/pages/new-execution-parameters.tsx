import { type JSX, useId } from "react";
import type { Info } from "../api/types";
import { plural } from "../lib/format";
import {
  parameterValue,
  unlistedParameterErrors,
  type WizardAction,
  type WizardState,
} from "../state/wizard";
import { NewExecutionField } from "./new-execution-field";
import { NewExecutionParameterInput } from "./new-execution-parameter-input";

interface NewExecutionParametersProps {
  state: WizardState;
  info: Info;
  dispatch: (action: WizardAction) => void;
}

export function NewExecutionParameters({
  state,
  info,
  dispatch,
}: NewExecutionParametersProps): JSX.Element {
  const id = useId();
  const scanned = state.scanned ?? [];
  // While a refused create rescans, the error may yet find its input.
  const unlisted = state.busy ? [] : unlistedParameterErrors(state);
  const lead =
    scanned.length === 0
      ? "This collection's scenarios use no parameter."
      : `The parameters this collection's scenarios use. ${
          scanned.length === 1 ? "It needs a value." : `All ${scanned.length} need a value.`
        }`;
  return (
    <div className="wizard-body">
      <section className="wizard-section" aria-labelledby={`${id}-parameters`}>
        <h2 id={`${id}-parameters`} className="wizard-section-title">
          Parameters
        </h2>
        <p className="field-hint">{lead}</p>
        {unlisted.length > 0 && (
          <div role="alert" className="notice notice-error">
            <p className="notice-title">{unlisted.join(" ")}</p>
          </div>
        )}
        {scanned.map((p) => (
          <NewExecutionField
            key={p.name}
            label={p.name}
            mono
            required
            hint={[p.description, `Used in ${plural(p.numberOfScenarios, "scenario", "scenarios")}`]
              .filter((s) => s !== undefined)
              .map((s) => (/[.!?]$/.test(s) ? s : `${s}.`))
              .join(" ")}
            errors={state.fieldErrors[`parameters.${p.name}`]}
            announce
            input={(props) => (
              <NewExecutionParameterInput
                parameter={p}
                field={props}
                value={parameterValue(state, p.name)}
                onChange={(value) => dispatch({ type: "parameter", name: p.name, value })}
                onBlur={() => dispatch({ type: "parameter-blur", name: p.name })}
              />
            )}
          />
        ))}
      </section>
      <section className="wizard-section" aria-labelledby={`${id}-configuration`}>
        <h2 id={`${id}-configuration`} className="wizard-section-title">
          Configuration
        </h2>
        <p className="field-hint">How this execution runs.</p>
        <NewExecutionField
          label="Maximum concurrency"
          hint={`Scenarios that may run at the same time. This machine allows up to ${info.maximumConcurrency}.`}
          errors={state.fieldErrors.maximumConcurrency}
          input={(props) => (
            <input
              {...props}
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
          )}
        />
      </section>
    </div>
  );
}
