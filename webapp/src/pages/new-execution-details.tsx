import type { JSX } from "react";
import { Icon } from "../components/icon";
import type { WizardAction, WizardState } from "../state/wizard";
import { NewExecutionField } from "./new-execution-field";

interface NewExecutionDetailsProps {
  state: WizardState;
  dispatch: (action: WizardAction) => void;
}

export function NewExecutionDetails({ state, dispatch }: NewExecutionDetailsProps): JSX.Element {
  const parameterErrors = Object.entries(state.fieldErrors)
    .filter(([field]) => field === "parameters" || field.startsWith("parameters."))
    .flatMap(([field, reasons]) => reasons.map((reason) => `${field}: ${reason}`));
  return (
    <div className="wizard-body">
      <NewExecutionField
        label="Name"
        errors={state.fieldErrors.name}
        input={(props) => (
          <input
            {...props}
            type="text"
            className="input"
            required
            autoComplete="off"
            value={state.name}
            onChange={(e) => dispatch({ type: "edit", field: "name", value: e.target.value })}
          />
        )}
      />
      <div className="wizard-row">
        <NewExecutionField
          label="Collection"
          hint="The collection or feature intended to execute"
          boxed
          errors={state.fieldErrors.path}
          input={(props) => (
            <input
              {...props}
              type="text"
              className="input input-mono"
              required
              autoComplete="off"
              title={state.path}
              value={state.path}
              onChange={(e) => dispatch({ type: "edit", field: "path", value: e.target.value })}
            />
          )}
        />
        <NewExecutionField
          label="Report"
          hint="The directory where report is written"
          boxed
          errors={state.fieldErrors.reportDirectory}
          input={(props) => (
            <input
              {...props}
              type="text"
              className="input input-mono"
              required
              autoComplete="off"
              title={state.reportDirectory}
              value={state.reportDirectory}
              onChange={(e) =>
                dispatch({ type: "edit", field: "reportDirectory", value: e.target.value })
              }
            />
          )}
        />
      </div>
      <fieldset className="wizard-parameters">
        <legend className="wizard-legend">Parameters</legend>
        <div className="wizard-parameter-head" aria-hidden="true">
          <span>Key</span>
          <span>Value</span>
        </div>
        {state.parameters.map((parameter, index) => (
          // Rows have no identity of their own; their order is the identity.
          // biome-ignore lint/suspicious/noArrayIndexKey: see above.
          <div key={index} className="wizard-parameter">
            <input
              type="text"
              className="input input-mono"
              aria-label="Parameter name"
              value={parameter.key}
              onChange={(e) =>
                dispatch({
                  type: "parameter-edit",
                  index,
                  parameter: { ...parameter, key: e.target.value },
                })
              }
            />
            <input
              type="text"
              className="input input-mono"
              aria-label="Parameter value"
              value={parameter.value}
              onChange={(e) =>
                dispatch({
                  type: "parameter-edit",
                  index,
                  parameter: { ...parameter, value: e.target.value },
                })
              }
            />
            <button
              type="button"
              className="icon-button"
              aria-label="Remove this parameter"
              onClick={() => dispatch({ type: "parameter-remove", index })}
            >
              <Icon name="close" size={16} />
            </button>
          </div>
        ))}
        {parameterErrors.length > 0 && (
          <ul className="field-errors">
            {parameterErrors.map((e) => (
              <li key={e}>{e}</li>
            ))}
          </ul>
        )}
        <div>
          <button
            type="button"
            className="button button-dashed"
            onClick={() => dispatch({ type: "parameter-add" })}
          >
            <Icon name="plus" size={16} />
            Add parameter
          </button>
        </div>
      </fieldset>
    </div>
  );
}
