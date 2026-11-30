import { type JSX, useReducer } from "react";
import type { ApiClient } from "../api/client";
import type { Info } from "../api/types";
import { Icon } from "../components/icon";
import { Modal } from "../components/modal";
import type { Route } from "../lib/route";
import {
  canStart,
  initialWizard,
  stepsWithErrors,
  toExecutionCreate,
  WIZARD_STEPS,
  type WizardStep,
  wizardReducer,
} from "../state/wizard";
import { NewExecutionConfiguration } from "./new-execution-configuration";
import { NewExecutionDetails } from "./new-execution-details";
import { NewExecutionFiles } from "./new-execution-files";

interface NewExecutionDialogProps {
  client: ApiClient;
  info: Info;
  onClose: () => void;
  navigate: (to: Route) => void;
}

const STEP_LABEL: Readonly<Record<WizardStep, string>> = {
  details: "Details",
  files: "Files",
  configuration: "Configuration",
};

export function NewExecutionDialog({
  client,
  info,
  onClose,
  navigate,
}: NewExecutionDialogProps): JSX.Element {
  const [state, dispatch] = useReducer(wizardReducer, info, initialWizard);
  const flagged = stepsWithErrors(state);
  const current = WIZARD_STEPS.indexOf(state.step);

  const next = (): void => {
    dispatch({ type: "next" });
    if (state.step === "details") {
      client.validate(state.collection).then(
        (validation) => dispatch({ type: "validated", validation }),
        (error: unknown) => dispatch({ type: "rejected", error }),
      );
    }
  };

  const start = (): void => {
    dispatch({ type: "submit" });
    client.createExecution(toExecutionCreate(state)).then(
      (execution) => {
        onClose();
        navigate({ page: "execution", executionId: execution.id });
      },
      (error: unknown) => dispatch({ type: "rejected", error }),
    );
  };

  const cancel = (
    <button type="button" className="button" onClick={onClose}>
      Cancel
    </button>
  );

  return (
    <Modal title="Execution" open={true} onClose={onClose}>
      <div className="wizard" aria-busy={state.busy}>
        <ol className="wizard-steps">
          {WIZARD_STEPS.map((step, index) => {
            const done = index < current;
            const failing = flagged.has(step);
            const marker = failing
              ? "error"
              : done
                ? "done"
                : step === state.step
                  ? "current"
                  : "todo";
            return [
              index > 0 && (
                <li
                  key={`${step}-connector`}
                  className="wizard-step-connector"
                  aria-hidden="true"
                />
              ),
              <li
                key={step}
                className={`wizard-step wizard-step-${marker}`}
                aria-current={step === state.step ? "step" : undefined}
                data-error={failing ? "true" : undefined}
              >
                <span className="wizard-step-number">
                  {marker === "done" ? (
                    <Icon name="check" size={14} />
                  ) : marker === "error" ? (
                    <Icon name="warning" size={14} />
                  ) : (
                    index + 1
                  )}
                </span>
                {STEP_LABEL[step]}
                {failing && <span className="visually-hidden"> (has problems)</span>}
              </li>,
            ];
          })}
        </ol>
        {state.step === "details" && (
          <NewExecutionDetails client={client} state={state} dispatch={dispatch} />
        )}
        {state.step === "files" && state.validation !== undefined && (
          <NewExecutionFiles collection={state.collection} validation={state.validation} />
        )}
        {state.step === "configuration" && (
          <NewExecutionConfiguration state={state} info={info} dispatch={dispatch} />
        )}
        {state.formError !== undefined && (
          <div role="alert" className="notice notice-error">
            <p className="notice-title">{state.formError}</p>
          </div>
        )}
        <div className="wizard-actions">
          {state.step === "details" ? (
            cancel
          ) : (
            <button
              type="button"
              className="button"
              disabled={state.busy}
              onClick={() => dispatch({ type: "back" })}
            >
              <Icon name="back" />
              Back
            </button>
          )}
          <div className="wizard-actions-end">
            {state.step !== "details" && cancel}
            {state.step === "configuration" ? (
              <button
                type="button"
                className="button button-primary"
                disabled={!canStart(state)}
                onClick={start}
              >
                <Icon name="play" />
                Start
              </button>
            ) : (
              <button
                type="button"
                className="button button-primary"
                disabled={
                  state.busy || (state.step === "files" && state.validation?.state !== "OK")
                }
                onClick={next}
              >
                <Icon name="arrow" />
                Next
              </button>
            )}
          </div>
        </div>
      </div>
    </Modal>
  );
}
