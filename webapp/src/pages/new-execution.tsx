import { type JSX, useEffect, useReducer, useRef, useState } from "react";
import type { ApiClient } from "../api/client";
import type { Info } from "../api/types";
import { Breadcrumb } from "../components/breadcrumb";
import { Icon } from "../components/icon";
import { Modal } from "../components/modal";
import { useResource } from "../hooks/use-resource";
import { useLeaveGuard, useRoute } from "../hooks/use-route";
import {
  holdsChoices,
  initialWizard,
  stepsWithErrors,
  toExecutionCreate,
  WIZARD_STEPS,
  type WizardStep,
  wizardReducer,
} from "../state/wizard";
import { NewExecutionCollection } from "./new-execution-collection";
import { NewExecutionConfirm } from "./new-execution-confirm";
import { NewExecutionFiles } from "./new-execution-files";
import { NewExecutionParameters } from "./new-execution-parameters";

interface NewExecutionPageProps {
  client: ApiClient;
  info: Info;
}

const STEP_LABEL: Readonly<Record<WizardStep, string>> = {
  collection: "Collection",
  files: "Files",
  parameters: "Parameters",
  confirm: "Confirm",
};

const STEP_LEAD: Readonly<Record<WizardStep, string>> = {
  collection: "Describe the execution and pick the collection to run.",
  files:
    "The files of the collection. Select one to read it. They are checked before anything runs.",
  parameters: "Give every parameter a value and set how the execution runs.",
  confirm: "Check the choices. The execution starts as soon as you confirm.",
};

export function NewExecutionPage({ client, info }: NewExecutionPageProps): JSX.Element {
  const [state, dispatch] = useReducer(wizardReducer, undefined, initialWizard);
  const { navigate } = useRoute();
  const guard = useLeaveGuard(holdsChoices(state));
  // Each Check again reads the shown file again too.
  const [revision, setRevision] = useState(0);
  const listed = useResource("executions", () => client.listExecutions());
  useEffect(() => {
    if (listed.status === "ready") {
      dispatch({ type: "taken", names: listed.value.items.map((e) => e.name) });
    }
  }, [listed]);
  const flagged = stepsWithErrors(state);
  const current = WIZARD_STEPS.indexOf(state.step);
  // A create answered after the user left must not take them to the live page.
  const gone = useRef(false);
  useEffect(() => {
    gone.current = false;
    return () => {
      gone.current = true;
    };
  }, []);
  // Once the answer to Next or Start settles, focus goes to the first field in error; a new step
  // with none focuses its heading, so the change is announced.
  const wizard = useRef<HTMLDivElement>(null);
  const heading = useRef<HTMLHeadingElement>(null);
  const answered = useRef(false);
  const shownStep = useRef(state.step);
  useEffect(() => {
    if (state.busy) {
      return;
    }
    const moved = shownStep.current !== state.step;
    shownStep.current = state.step;
    if (!answered.current && !moved) {
      return;
    }
    answered.current = false;
    const invalid = wizard.current?.querySelector<HTMLElement>('[aria-invalid="true"]');
    if (invalid) {
      invalid.focus();
    } else if (moved) {
      heading.current?.focus();
    }
  });

  const scan = (): void => {
    client.listCollectionParameters(state.collection).then(
      (parameters) => dispatch({ type: "scanned", parameters: parameters.items }),
      // shortcut: a failed rescan keeps the old list, so the error shows as the step's own.
      () => dispatch({ type: "scanned", parameters: state.scanned ?? [] }),
    );
  };

  const validate = (): void => {
    client.validate(state.collection).then(
      (validation) => dispatch({ type: "validated", validation }),
      (error: unknown) => dispatch({ type: "rejected", error }),
    );
  };

  const next = (): void => {
    // The reducer decides whether Next asks the server; the same call tells the page.
    const asks = !state.busy && wizardReducer(state, { type: "next" }).busy;
    answered.current = true;
    dispatch({ type: "next" });
    if (!asks) {
      return;
    }
    if (state.step === "collection") {
      validate();
    } else {
      client.listCollectionParameters(state.collection).then(
        (parameters) => dispatch({ type: "scanned", parameters: parameters.items }),
        (error: unknown) => dispatch({ type: "rejected", error }),
      );
    }
  };

  const check = (): void => {
    dispatch({ type: "check" });
    setRevision((r) => r + 1);
    validate();
  };

  const start = (): void => {
    const submitted = wizardReducer(state, { type: "submit" });
    answered.current = true;
    dispatch({ type: "submit" });
    client.createExecution(toExecutionCreate(state)).then(
      (execution) => gone.current || guard.leave({ page: "execution", executionId: execution.id }),
      (error: unknown) => {
        dispatch({ type: "rejected", error });
        // The reducer stays busy when a parameter error needs the parameters scanned again.
        if (wizardReducer(submitted, { type: "rejected", error }).busy) {
          scan();
        }
      },
    );
  };

  const leave = (): void => {
    gone.current = true;
    guard.leave();
  };

  const filesBlocked = state.step === "files" && state.validation?.state !== "OK";
  return (
    <div className="wizard-page">
      <Breadcrumb items={[{ label: "Home", to: { page: "home" } }, { label: "New execution" }]} />
      <section className="wizard-head">
        <h1 className="page-title">New execution</h1>
        <ol className="wizard-steps">
          {WIZARD_STEPS.map((step, index) => {
            const done = index < current;
            const failing = flagged.has(step);
            // The current step keeps its number; its problems are told in words.
            const marker =
              step === state.step ? "current" : failing ? "error" : done ? "done" : "todo";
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
                {done && !failing && <span className="visually-hidden"> (done)</span>}
                {failing && <span className="visually-hidden"> (has problems)</span>}
              </li>,
            ];
          })}
        </ol>
        <h2 ref={heading} tabIndex={-1} className="page-lead wizard-step-heading">
          <span className="visually-hidden">{STEP_LABEL[state.step]}: </span>
          {STEP_LEAD[state.step]}
        </h2>
      </section>
      <div className="wizard" aria-busy={state.busy} ref={wizard}>
        {state.step === "collection" && (
          <NewExecutionCollection client={client} state={state} dispatch={dispatch} />
        )}
        {state.step === "files" && state.validation !== undefined && (
          <NewExecutionFiles
            client={client}
            collection={state.collection}
            validation={state.validation}
            busy={state.busy}
            revision={revision}
            onCheck={check}
          />
        )}
        {state.step === "parameters" && (
          <NewExecutionParameters state={state} info={info} dispatch={dispatch} />
        )}
        {state.step === "confirm" && <NewExecutionConfirm state={state} info={info} />}
        {state.formError !== undefined && (
          <div role="alert" className="notice notice-error">
            <p className="notice-title">{state.formError}</p>
          </div>
        )}
        <div className="wizard-actions">
          {state.step === "collection" ? (
            <span />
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
            {filesBlocked && (
              <p id="wizard-blocked" className="wizard-blocked">
                Fix the problems to continue
              </p>
            )}
            <button type="button" className="button" onClick={() => navigate({ page: "home" })}>
              Cancel
            </button>
            {state.step === "confirm" ? (
              <button
                type="button"
                className="button button-primary"
                disabled={state.busy}
                onClick={start}
              >
                <Icon name="play" />
                Start
              </button>
            ) : (
              <button
                type="button"
                className="button button-primary"
                disabled={state.busy || filesBlocked}
                aria-describedby={filesBlocked ? "wizard-blocked" : undefined}
                onClick={next}
              >
                Next
                <Icon name="arrow" />
              </button>
            )}
          </div>
        </div>
      </div>
      <Modal
        title="Leave the new execution?"
        open={guard.pending !== undefined}
        onClose={guard.stay}
      >
        <p>The choices made here are lost when you leave.</p>
        <div className="leave-actions">
          <button type="button" className="button" onClick={guard.stay}>
            Stay
          </button>
          <button type="button" className="button button-danger" onClick={leave}>
            Leave
          </button>
        </div>
      </Modal>
    </div>
  );
}
