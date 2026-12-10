import { type JSX, useEffect, useReducer, useRef, useState } from "react";
import { type ApiClient, isApiError } from "../api/client";
import { openProject, validate } from "../api/open-project";
import type { Execution, Info, Project } from "../api/types";
import { Breadcrumb } from "../components/breadcrumb";
import { Button } from "../components/button";
import { ErrorNotice } from "../components/error-notice";
import { FetchWarning } from "../components/fetch-warning";
import { Icon } from "../components/icon";
import { Link } from "../components/link";
import { Modal } from "../components/modal";
import { useResource } from "../hooks/use-resource";
import { useLeaveGuard, useRoute } from "../hooks/use-route";
import { useWizardOpen } from "../hooks/use-wizard-open";
import { plural } from "../lib/format";
import { selectedCount, selectionEntries } from "../state/files";
import {
  holdsChoices,
  initialWizard,
  nextLock,
  stepsWithErrors,
  toExecutionCreate,
  WIZARD_STEPS,
  type WizardStep,
  wizardReducer,
} from "../state/wizard";
import { NewExecutionConfirm } from "./new-execution-confirm";
import { NewExecutionParameters } from "./new-execution-parameters";
import { NewExecutionScope } from "./new-execution-scope";
import { NotFound } from "./not-found";

interface NewExecutionPageProps {
  client: ApiClient;
  info: Info;
  // The project to run: its name, from the address.
  name: string;
  // The finished execution a retry copies, from the address.
  from?: string;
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

export function NewExecutionPage({ client, info, name, from }: NewExecutionPageProps): JSX.Element {
  const project = useResource(`project:${name}`, () => client.getProject(name));
  const source = useResource(`execution:${from ?? ""}`, () =>
    from === undefined
      ? Promise.resolve(undefined)
      : client.getExecution(from).then((snapshot) => snapshot.value),
  );
  // Opening fetches a Git project: preset files changed in Sauron are discarded only once the user says so.
  const [discard, setDiscard] = useState(false);
  const { navigate } = useRoute();
  const crumbs = [
    { label: "Home", to: { page: "home" } as const },
    { label: name, to: { page: "project", name, tab: "executions" } as const },
    { label: "New execution" },
  ];
  // A source pruned since, or of another project, is no page to retry from.
  if (
    (source.status === "failed" && isApiError(source.error, "NOT_FOUND")) ||
    (source.status === "ready" && source.value !== undefined && source.value.project !== name)
  ) {
    return <NotFound />;
  }
  if (project.status !== "ready" || source.status !== "ready") {
    return (
      <div className="wizard-page">
        <Breadcrumb items={crumbs} />
        <div role="status">
          {(project.status === "loading" || source.status === "loading") && (
            <p className="muted">Loading the project…</p>
          )}
          {project.status === "failed" && <ErrorNotice error={project.error} alert={false} />}
          {source.status === "failed" && <ErrorNotice error={source.error} alert={false} />}
        </div>
      </div>
    );
  }
  if (project.value.kind === "git" && project.value.presetsChanged === true && !discard) {
    return (
      <div className="wizard-page">
        <Breadcrumb items={crumbs} />
        <p className="muted" role="status">
          Not fetched: the local preset files differ from the repository.
        </p>
        <FetchWarning
          open
          onFetch={() => setDiscard(true)}
          onCancel={() => navigate({ page: "project", name, tab: "presets" })}
        />
      </div>
    );
  }
  return (
    <Wizard
      key={name}
      client={client}
      info={info}
      project={project.value}
      source={source.value}
      crumbs={crumbs}
    />
  );
}

interface WizardProps {
  client: ApiClient;
  info: Info;
  project: Project;
  source?: Execution;
  crumbs: React.ComponentProps<typeof Breadcrumb>["items"];
}

function Wizard({ client, info, project, source, crumbs }: WizardProps): JSX.Element {
  const [state, dispatch] = useReducer(wizardReducer, undefined, () =>
    initialWizard(project.name, source),
  );
  const { navigate } = useRoute();
  const guard = useLeaveGuard(holdsChoices(state));
  // Check again re-reads a local project's files; a Git project's commit already keys them.
  const [revision, setRevision] = useState(0);
  const gone = useWizardOpen(client, project.name, dispatch);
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
    const query = { commit: state.commit, scenario: scenario() };
    Promise.all([
      client.listProjectParameters(project.name, query),
      // The presets failing does not stop the step: it says so in their section.
      client.listPresets(project.name, query).then(
        (presets) => ({ presets: presets.items, presetScenarioCount: presets.scenarioCount }),
        (presetsError: unknown) => ({ presetsError }),
      ),
    ]).then(
      ([parameters, presets]) =>
        dispatch({ type: "scanned", parameters: parameters.items, ...presets }),
      onError ??
        (() =>
          dispatch({
            type: "scanned",
            parameters: state.scanned ?? [],
            presets: state.presets,
            presetScenarioCount: state.presetScenarioCount,
            presetsError: state.presetsError,
          })),
    );
  };

  const reread = (): void => {
    if (project.kind !== "git") {
      setRevision((r) => r + 1);
    }
  };

  // Only for a project that did not open: once open, the wizard keeps the commit it showed.
  const openAgain = (): void => {
    dispatch({ type: "check" });
    openProject(client, project.name, scenario()).then(
      (opened) =>
        dispatch({ type: "opened", commit: opened.commit, validation: opened.validation }),
      (error: unknown) => dispatch({ type: "rejected", error }),
    );
  };

  const check = (): void => {
    dispatch({ type: "check" });
    reread();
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
  const locked = nextLock(state);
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
        {state.retry !== undefined && (
          <div role="note" aria-label="Retry" className="wizard-status retry-note">
            <span className="wizard-status-badge retry-note-badge">
              <Icon name="retry" size={13} />
              RETRY
            </span>
            <span className="wizard-status-text retry-note-text">
              <span className="retry-note-title">
                Retrying{" "}
                <Link to={{ page: "execution", executionId: state.retry.id }}>
                  {state.retry.name}
                </Link>
              </span>
              <span className="muted">
                Its selection, parameter values, concurrency and description are filled in. It runs
                on the current commit.
              </span>
            </span>
          </div>
        )}
      </section>
      <div className="wizard" aria-busy={state.busy} ref={wizard}>
        {state.step === "scope" && (
          <NewExecutionScope
            client={client}
            project={project}
            state={state}
            dispatch={dispatch}
            revision={revision}
            onFetch={openAgain}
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
            <Button icon="back" disabled={state.busy} onClick={() => dispatch({ type: "back" })}>
              Back
            </Button>
          )}
          <div className="wizard-actions-end">
            {state.step === "scope" && state.validation !== undefined && locked === undefined && (
              <span className="wizard-count">
                {plural(
                  selectedCount(state.selection, state.validation).scenarios,
                  "scenario",
                  "scenarios",
                )}{" "}
                selected
              </span>
            )}
            <Button
              onClick={() => navigate({ page: "project", name: project.name, tab: "executions" })}
            >
              Cancel
            </Button>
            {state.step === "confirm" ? (
              <Button variant="primary" icon="play" disabled={state.busy} onClick={start}>
                Start
              </Button>
            ) : (
              // Locked, Next is drawn dashed with its reason, which the stylesheet puts before Cancel.
              <Button
                variant="primary"
                icon="arrow"
                disabled={state.busy || blocked}
                onClick={next}
                {...(locked === undefined ? {} : { locked })}
              >
                Next
              </Button>
            )}
          </div>
        </div>
      </div>
      <Modal
        title="Leave the new execution?"
        open={guard.pending !== undefined}
        onClose={guard.stay}
        actions={
          <>
            <Button onClick={guard.stay}>Stay</Button>
            <Button variant="destructive" onClick={leave}>
              Leave
            </Button>
          </>
        }
      >
        <p>The choices made here are lost when you leave.</p>
      </Modal>
    </div>
  );
}
