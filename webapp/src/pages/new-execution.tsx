import { type JSX, useEffect, useReducer, useRef, useState } from "react";
import type { ApiClient } from "../api/client";
import { openProject, validate } from "../api/open-project";
import type { Info, Project } from "../api/types";
import { Breadcrumb } from "../components/breadcrumb";
import { ErrorNotice } from "../components/error-notice";
import { Icon } from "../components/icon";
import { Modal } from "../components/modal";
import { useResource } from "../hooks/use-resource";
import { useLeaveGuard, useRoute } from "../hooks/use-route";
import { selectionEntries } from "../state/files";
import {
  holdsChoices,
  initialWizard,
  stepsWithErrors,
  toExecutionCreate,
  WIZARD_STEPS,
  type WizardStep,
  wizardReducer,
} from "../state/wizard";
import { NewExecutionConfirm } from "./new-execution-confirm";
import { NewExecutionParameters } from "./new-execution-parameters";
import { NewExecutionScope } from "./new-execution-scope";

interface NewExecutionPageProps {
  client: ApiClient;
  info: Info;
  // The project to run: its name, from the address.
  name: string;
}

const STEP_LABEL: Readonly<Record<WizardStep, string>> = {
  scope: "Scope",
  parameters: "Parameters",
  confirm: "Confirm",
};

const STEP_LEAD: Readonly<Record<WizardStep, string>> = {
  scope:
    "Name the execution and choose what it runs. The files are checked before anything starts.",
  parameters: "Give every parameter a value and set how the execution runs.",
  confirm: "Check the choices. The execution starts as soon as you confirm.",
};

export function NewExecutionPage({ client, info, name }: NewExecutionPageProps): JSX.Element {
  const project = useResource(`project:${name}`, () => client.getProject(name));
  const crumbs = [
    { label: "Home", to: { page: "home" } as const },
    { label: name, to: { page: "project", name, tab: "executions" } as const },
    { label: "New execution" },
  ];
  if (project.status !== "ready") {
    return (
      <div className="wizard-page">
        <Breadcrumb items={crumbs} />
        <div role="status">
          {project.status === "loading" && <p className="muted">Loading the project…</p>}
          {project.status === "failed" && <ErrorNotice error={project.error} alert={false} />}
        </div>
      </div>
    );
  }
  return <Wizard key={name} client={client} info={info} project={project.value} crumbs={crumbs} />;
}

interface WizardProps {
  client: ApiClient;
  info: Info;
  project: Project;
  crumbs: React.ComponentProps<typeof Breadcrumb>["items"];
}

function Wizard({ client, info, project, crumbs }: WizardProps): JSX.Element {
  const [state, dispatch] = useReducer(wizardReducer, project.name, initialWizard);
  const { navigate } = useRoute();
  const guard = useLeaveGuard(holdsChoices(state));
  // Each Check again reads the shown file again too.
  const [revision, setRevision] = useState(0);
  const [fetchedAt, setFetchedAt] = useState<number>();
  // The page opens fetched: the commit it shows is the one the execution runs.
  const gone = useRef(false);
  useEffect(() => {
    gone.current = false;
    client.listExecutions({ project: project.name }).then(
      (listed) =>
        gone.current || dispatch({ type: "taken", names: listed.items.map((e) => e.name) }),
      () => undefined,
    );
    openProject(client, project.name).then(
      (opened) => {
        if (!gone.current) {
          setFetchedAt(opened.fetchedAt);
          dispatch({ type: "opened", commit: opened.commit, validation: opened.validation });
        }
      },
      (error: unknown) => gone.current || dispatch({ type: "rejected", error }),
    );
    return () => {
      gone.current = true;
    };
  }, [client, project.name]);
  const flagged = stepsWithErrors(state);
  const current = WIZARD_STEPS.indexOf(state.step);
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

  const scenario = (): readonly string[] =>
    state.validation === undefined
      ? []
      : (selectionEntries(state.selection, state.validation) ?? []);

  const scan = (onError?: (error: unknown) => void): void => {
    client
      .listProjectParameters(project.name, { commit: state.commit, scenario: scenario() })
      .then(
        (parameters) => dispatch({ type: "scanned", parameters: parameters.items }),
        onError ?? (() => dispatch({ type: "scanned", parameters: state.scanned ?? [] })),
      );
  };

  const fetchAgain = (): void => {
    dispatch({ type: "check" });
    setRevision((r) => r + 1);
    openProject(client, project.name, scenario()).then(
      (opened) => {
        setFetchedAt(opened.fetchedAt);
        dispatch({ type: "opened", commit: opened.commit, validation: opened.validation });
      },
      (error: unknown) => dispatch({ type: "rejected", error }),
    );
  };

  const check = (): void => {
    dispatch({ type: "check" });
    setRevision((r) => r + 1);
    validate(client, project.name, state.commit, scenario()).then(
      (validation) => dispatch({ type: "opened", commit: state.commit, validation }),
      (error: unknown) => dispatch({ type: "rejected", error }),
    );
  };

  const next = (): void => {
    // The reducer decides whether Next asks the server; the same call tells the page.
    const asks = !state.busy && wizardReducer(state, { type: "next" }).busy;
    answered.current = true;
    dispatch({ type: "next" });
    if (asks) {
      scan((error) => dispatch({ type: "rejected", error }));
    }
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

  const blocked = state.step === "scope" && state.validation === undefined;
  return (
    <div className="wizard-page">
      <Breadcrumb items={crumbs} />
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
        {state.step === "scope" && (
          <NewExecutionScope
            client={client}
            project={project}
            state={state}
            dispatch={dispatch}
            fetchedAt={fetchedAt}
            revision={revision}
            onFetch={fetchAgain}
            onCheck={check}
          />
        )}
        {state.step === "parameters" && (
          <NewExecutionParameters project={project} state={state} info={info} dispatch={dispatch} />
        )}
        {state.step === "confirm" && (
          <NewExecutionConfirm project={project} state={state} info={info} />
        )}
        {state.formError !== undefined && (
          <div role="alert" className="notice notice-error">
            <p className="notice-title">{state.formError}</p>
          </div>
        )}
        <div className="wizard-actions">
          {state.step === "scope" ? (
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
            <button
              type="button"
              className="button"
              onClick={() => navigate({ page: "project", name: project.name, tab: "executions" })}
            >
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
                disabled={state.busy || blocked}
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
