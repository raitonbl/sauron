import { type JSX, useState } from "react";
import type { ApiClient } from "../api/client";
import type { Project } from "../api/types";
import { FilterInput } from "../components/filter-input";
import { Icon } from "../components/icon";
import { plural, timeOfDay } from "../lib/format";
import {
  featuresOf,
  fileCheck,
  fileText,
  filterFiles,
  firstFile,
  isFeature,
  type ProblemLine,
  problemLinesOf,
  scenarioChecked,
  scopeProblems,
  scopeSummary,
  selectionText,
} from "../state/files";
import { errorsUnder, MAX_DESCRIPTION, type WizardAction, type WizardState } from "../state/wizard";
import { NewExecutionField } from "./new-execution-field";
import { ProblemList } from "./problem-list";
import { ProjectFileViewer } from "./project-file-viewer";

interface NewExecutionScopeProps {
  client: ApiClient;
  project: Project;
  state: WizardState;
  dispatch: (action: WizardAction) => void;
  // When the project was fetched, and the reads of its files after a check.
  fetchedAt: number | undefined;
  revision: number;
  onFetch: () => void;
  onCheck: () => void;
}

export function NewExecutionScope({
  client,
  project,
  state,
  dispatch,
  fetchedAt,
  revision,
  onFetch,
  onCheck,
}: NewExecutionScopeProps): JSX.Element {
  const length = [...state.description].length;
  const { validation, selection } = state;
  return (
    <div className="wizard-body">
      <section className="wizard-section" aria-labelledby="wizard-details">
        <h2 id="wizard-details" className="wizard-section-title">
          Details
        </h2>
        <NewExecutionField
          label="Name"
          required
          hint="No other execution of this project may have the same name."
          errors={state.fieldErrors.name}
          input={(props) => (
            <input
              {...props}
              type="text"
              className="input"
              required
              autoComplete="off"
              value={state.name}
              onChange={(e) => dispatch({ type: "name", value: e.target.value })}
            />
          )}
        />
        <NewExecutionField
          label="Description"
          optional
          hint={`${length} of ${MAX_DESCRIPTION} characters`}
          errors={state.fieldErrors.description}
          input={(props) => (
            <textarea
              {...props}
              className="input wizard-textarea"
              rows={2}
              value={state.description}
              onChange={(e) => dispatch({ type: "description", value: e.target.value })}
            />
          )}
        />
      </section>
      <section className="wizard-section" aria-labelledby="wizard-scope">
        <h2 id="wizard-scope" className="wizard-section-title">
          Scope
        </h2>
        <p className="field-hint">
          Tick the feature files and the scenarios to run. Select a file to read it.
        </p>
        {validation === undefined ? (
          <>
            <p role="status" className="muted">
              {state.formError !== undefined
                ? "The project could not be opened."
                : project.kind === "git"
                  ? "Fetching the project…"
                  : "Reading the project…"}
            </p>
            {state.formError !== undefined && (
              <div>
                <button type="button" className="button" disabled={state.busy} onClick={onFetch}>
                  Try again
                </button>
              </div>
            )}
          </>
        ) : (
          <ScopeBody
            client={client}
            project={project}
            state={state}
            validation={validation}
            selection={selection}
            dispatch={dispatch}
            fetchedAt={fetchedAt}
            revision={revision}
            onFetch={onFetch}
            onCheck={onCheck}
            errors={errorsUnder(state, "scenario")}
          />
        )}
      </section>
    </div>
  );
}

interface ScopeBodyProps extends Omit<NewExecutionScopeProps, "state"> {
  state: WizardState;
  validation: NonNullable<WizardState["validation"]>;
  selection: WizardState["selection"];
  errors: readonly string[];
}

function ScopeBody({
  client,
  project,
  state,
  validation,
  selection,
  dispatch,
  fetchedAt,
  revision,
  onFetch,
  onCheck,
  errors,
}: ScopeBodyProps): JSX.Element {
  const [query, setQuery] = useState("");
  const [opened, setOpened] = useState<ReadonlySet<string>>(new Set());
  const [chosen, setChosen] = useState<string>();
  const [target, setTarget] = useState<{ path: string; line: number }>();
  const all = validation.feature ?? [];
  const shown = all.some((f) => f.path === chosen) ? chosen : firstFile(validation);
  const { blocking, notices } = scopeProblems(validation, selection);
  const ok = blocking.length === 0;
  const files = filterFiles(validation, query).filter((f) => isFeature(f.path));
  const everything = featuresOf(validation).every((f) => fileCheck(selection, f) === "all");
  const pick = (p: ProblemLine): void => {
    setChosen(p.path);
    setTarget(p.line === undefined ? undefined : { path: p.path, line: p.line });
  };
  const toggleOpen = (path: string): void =>
    setOpened((was) => {
      const next = new Set(was);
      if (!next.delete(path)) {
        next.add(path);
      }
      return next;
    });
  return (
    <>
      <div className="wizard-status" role="status">
        <span className={ok ? "wizard-status-badge" : "wizard-status-badge wizard-status-invalid"}>
          {ok ? "OK" : "INVALID"}
        </span>
        <span className="wizard-status-text">
          {project.kind === "git" && (
            <>
              <code>{project.ref}</code> at{" "}
              <code title={state.commit}>{state.commit?.slice(0, 7)}</code>
              {fetchedAt === undefined
                ? ""
                : `, fetched at ${timeOfDay(new Date(fetchedAt).toISOString())}`}
              .{" "}
            </>
          )}
          {scopeSummary(validation, selection)}
        </span>
        {project.kind === "git" && (
          <button
            type="button"
            className="button wizard-status-check"
            aria-disabled={state.busy}
            onClick={() => state.busy || onFetch()}
          >
            Fetch again
          </button>
        )}
        {!ok && (
          <button
            type="button"
            className="button wizard-status-check"
            aria-disabled={state.busy}
            onClick={() => state.busy || onCheck()}
          >
            Check again
          </button>
        )}
      </div>
      <div className="wizard-files-layout">
        <section className="wizard-files" aria-label="Scope of the execution">
          <div className="scope-tools">
            <FilterInput
              label="Filter files"
              value={query}
              onChange={setQuery}
              placeholder="release"
              grow
            />
            <button
              type="button"
              className="button"
              onClick={() => dispatch({ type: "select-all", on: true })}
            >
              All
            </button>
            <button
              type="button"
              className="button"
              onClick={() => dispatch({ type: "select-all", on: false })}
            >
              None
            </button>
          </div>
          <label className="scope-root wizard-mono">
            <input
              type="checkbox"
              aria-label="Every file"
              checked={everything}
              onChange={() => dispatch({ type: "select-all", on: !everything })}
            />
            <Icon name="folder" size={16} />
            {project.name}
          </label>
          <ul
            className="wizard-file-list"
            aria-describedby={errors.length > 0 ? "scope-error" : undefined}
          >
            {files.map((f) => {
              const check = fileCheck(selection, f);
              const chosenScenarios = selection[f.path];
              const count =
                chosenScenarios === true ? f.numberOfScenarios : (chosenScenarios?.length ?? 0);
              const failing = (f.problem?.length ?? 0) > 0;
              const open = opened.has(f.path);
              const names = f.scenario ?? [];
              return (
                <li key={f.path}>
                  <div className="scope-file">
                    <input
                      type="checkbox"
                      aria-label={`Every scenario of ${f.path}`}
                      checked={check === "all"}
                      ref={(el) => {
                        if (el !== null) {
                          el.indeterminate = check === "some";
                        }
                      }}
                      onChange={() => dispatch({ type: "select-file", path: f.path })}
                    />
                    {names.length > 0 && (
                      <button
                        type="button"
                        className="scope-expand"
                        aria-expanded={open}
                        aria-label={`Scenarios of ${f.path}`}
                        onClick={() => toggleOpen(f.path)}
                      >
                        <Icon name={open ? "chevron-up" : "chevron"} size={16} />
                      </button>
                    )}
                    <button
                      type="button"
                      className="wizard-file"
                      aria-current={f.path === shown ? "true" : undefined}
                      onClick={() => setChosen(f.path)}
                    >
                      <span className="wizard-file-path">
                        <Icon name="file" size={16} />
                        {f.path}
                      </span>
                      <span
                        className={
                          failing ? "wizard-file-count wizard-file-failing" : "wizard-file-count"
                        }
                      >
                        {failing ? fileText(f) : `${count} of ${f.numberOfScenarios}`}
                      </span>
                    </button>
                  </div>
                  {open && (
                    <ul className="scope-scenarios">
                      {names.map((s) => (
                        <li key={s.name}>
                          <label className="scope-scenario">
                            <input
                              type="checkbox"
                              checked={scenarioChecked(selection, f, s.name)}
                              onChange={() =>
                                dispatch({ type: "select-scenario", path: f.path, name: s.name })
                              }
                            />
                            {s.name}
                          </label>
                        </li>
                      ))}
                    </ul>
                  )}
                </li>
              );
            })}
          </ul>
          {files.length === 0 && <p className="muted">No file matches the filter.</p>}
          <p className="wizard-files-total">{selectionText(selection, validation)}</p>
          {errors.length > 0 && (
            <ul id="scope-error" className="field-errors">
              {errors.map((e) => (
                <li key={e}>{e}</li>
              ))}
            </ul>
          )}
        </section>
        {shown !== undefined && (
          <ProjectFileViewer
            key={`${shown}@${state.commit ?? ""}`}
            client={client}
            project={project.name}
            commit={state.commit}
            path={shown}
            revision={revision}
            problems={problemLinesOf(validation, shown)}
            target={target}
          />
        )}
      </div>
      <ProblemList title="Problems" problems={blocking} onPick={pick} />
      <ProblemList
        title={`${plural(new Set(notices.map((n) => n.path)).size, "deselected file", "deselected files")} with problems, which do not stop this run`}
        problems={notices}
        onPick={pick}
        notice
      />
    </>
  );
}
