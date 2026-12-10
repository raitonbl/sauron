import { type JSX, useEffect, useRef, useState } from "react";
import type { ApiClient } from "../api/client";
import type { Project } from "../api/types";
import { Button } from "../components/button";
import { EmptyState } from "../components/empty-state";
import { Field } from "../components/field";
import { FilterInput } from "../components/filter-input";
import { Icon } from "../components/icon";
import { IconButton } from "../components/icon-button";
import { useResource } from "../hooks/use-resource";
import { plural } from "../lib/format";
import {
  featuresOf,
  fileCheck,
  fileText,
  narrowedText,
  type ProblemLine,
  problemLinesOf,
  scenarioAt,
  scenarioChecked,
  scenarioLines,
  scopeProblems,
  scopeRows,
  scopeSummary,
  scopeTags,
  selectionText,
  shownCount,
} from "../state/files";
import { errorsUnder, type WizardAction, type WizardState } from "../state/wizard";
import { ProblemList } from "./problem-list";
import { FileLines, ProjectFileViewer } from "./project-file-viewer";
import { RetryDropped } from "./retry-dropped";

// The files of one page of the list; a search looks in every file, then pages what it leaves.
const PAGE = 12;
// Past two tags, a scenario's row names how many more it carries.
const TAGS_SHOWN = 2;

interface NewExecutionScopeProps {
  client: ApiClient;
  project: Project;
  state: WizardState;
  dispatch: (action: WizardAction) => void;
  // Counts the checks, so a local project's file is read again after one.
  revision: number;
  onFetch: () => void;
  onCheck: () => void;
}

export function NewExecutionScope({
  client,
  project,
  state,
  dispatch,
  revision,
  onFetch,
  onCheck,
}: NewExecutionScopeProps): JSX.Element {
  const { validation, selection } = state;
  const proposed =
    state.retry !== undefined && !state.nameEdited && state.name !== state.retry.name;
  // A retry arrives on the name it proposes, ready to be changed.
  const name = useRef<HTMLInputElement>(null);
  const retrying = state.retry !== undefined;
  useEffect(() => {
    if (retrying) {
      name.current?.focus();
    }
  }, [retrying]);
  return (
    <div className="wizard-body">
      <section className="wizard-section" aria-labelledby="wizard-details">
        <h2 id="wizard-details" className="wizard-section-title">
          Details
        </h2>
        <div className="wizard-details">
          <Field
            label="Name"
            required
            {...(proposed ? { hint: `Proposed: ${state.retry?.name} is taken.` } : {})}
            errors={state.fieldErrors.name}
            input={(props) => (
              <input
                {...props}
                ref={name}
                type="text"
                className="input"
                required
                autoComplete="off"
                value={state.name}
                onChange={(e) => dispatch({ type: "name", value: e.target.value })}
              />
            )}
          />
          <Field
            label="Description"
            optional
            errors={state.fieldErrors.description}
            input={(props) => (
              <input
                {...props}
                type="text"
                className="input"
                autoComplete="off"
                value={state.description}
                onChange={(e) => dispatch({ type: "description", value: e.target.value })}
              />
            )}
          />
        </div>
      </section>
      <section className="wizard-section" aria-labelledby="wizard-scope">
        <div className="wizard-section-head">
          <h2 id="wizard-scope" className="wizard-section-title">
            Scope
          </h2>
          <p className="field-hint">
            One row per scenario, grouped by file. Search or filter by tag, tick what should run,
            and open a scenario to read it.
          </p>
        </div>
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
                <Button disabled={state.busy} onClick={onFetch}>
                  Try again
                </Button>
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
            revision={revision}
            onCheck={onCheck}
            errors={errorsUnder(state, "scenario")}
          />
        )}
      </section>
    </div>
  );
}

interface ScopeBodyProps extends Omit<NewExecutionScopeProps, "onFetch"> {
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
  revision,
  onCheck,
  errors,
}: ScopeBodyProps): JSX.Element {
  const [query, setQuery] = useState("");
  const [tags, setTags] = useState<readonly string[]>([]);
  const [onlySelected, setOnlySelected] = useState(false);
  // The first file of the page shown, among the files the filters leave.
  const [offset, setOffset] = useState(0);
  const [opened, setOpened] = useState<ReadonlySet<string>>(new Set());
  // The scenario read, and the problem line to focus in it.
  const [reading, setReading] = useState<{
    path: string;
    name: string;
    target?: object & { line: number };
  }>();
  // A problem no scenario holds, shown in its whole file.
  const [chosen, setChosen] = useState<{ path: string; line: number | undefined }>();
  const allTags = scopeTags(validation);
  const { blocking, notices } = scopeProblems(validation, selection);
  const ok = blocking.length === 0;
  const rows = scopeRows(validation, query, tags, onlySelected ? selection : undefined);
  // A search or a tag can be kept as the selection; Show only hides what is not selected.
  const filtering = query.trim() !== "" || tags.length > 0;
  const narrowed = filtering || onlySelected;
  const shown = shownCount(rows);
  const first = offset < rows.length ? offset : 0;
  const page = rows.slice(first, first + PAGE);
  const shownRows = rows.map((r) => ({ path: r.file.path, scenarios: r.scenarios }));
  const search = (value: string): void => {
    setQuery(value);
    setOffset(0);
  };
  const show = (selectedOnly: boolean): void => {
    setOnlySelected(selectedOnly);
    setOffset(0);
  };
  const toggleTag = (tag: string): void => {
    setTags((was) => (was.includes(tag) ? was.filter((t) => t !== tag) : [...was, tag]));
    setOffset(0);
  };
  const pick = (p: ProblemLine): void => {
    const at = featuresOf(validation).findIndex((f) => f.path === p.path);
    const file = featuresOf(validation)[at];
    const scenario =
      file === undefined || p.line === undefined ? undefined : scenarioAt(file, p.line);
    if (scenario === undefined || p.line === undefined) {
      setChosen({ path: p.path, line: p.line });
      return;
    }
    setChosen(undefined);
    setQuery("");
    setTags([]);
    setOnlySelected(false);
    setOffset(at - (at % PAGE));
    setOpened((was) => new Set([...was, p.path]));
    setReading({ path: p.path, name: scenario.name, target: { line: p.line } });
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
      <div className={ok ? "wizard-status wizard-status-ok" : "wizard-status"} role="status">
        <span className={ok ? "wizard-status-badge" : "wizard-status-badge wizard-status-invalid"}>
          <Icon name={ok ? "check" : "warning"} size={13} />
          {ok ? "OK" : "INVALID"}
        </span>
        <span className="wizard-status-text">
          {ok && project.kind === "git" && (
            <>
              <code>{project.ref}</code> at{" "}
              <code title={state.commit}>{state.commit?.slice(0, 7)}</code>, fetched when this page
              opened.{" "}
            </>
          )}
          {scopeSummary(validation, selection)}
        </span>
        {!ok && (
          <Button icon="retry" aria-disabled={state.busy} onClick={() => state.busy || onCheck()}>
            Check again
          </Button>
        )}
      </div>
      {state.retry?.dropped !== undefined && state.retry.dropped.length > 0 && (
        <RetryDropped source={state.retry.name} dropped={state.retry.dropped} />
      )}
      <section
        className={reading !== undefined || !ok ? "scope-panel scope-panel-tall" : "scope-panel"}
        aria-label="Scope of the execution"
      >
        <div className="scope-tools">
          <FilterInput
            label="Search"
            value={query}
            onChange={search}
            placeholder="scenario or file"
            grow
          />
          <div className="field">
            <span className="field-label">Show</span>
            {/* biome-ignore lint/a11y/useSemanticElements: a fieldset draws its legend, and the caption is already above. */}
            <div role="group" aria-label="Show" className="scope-pills">
              <button
                type="button"
                className="chip"
                aria-pressed={!onlySelected}
                onClick={() => show(false)}
              >
                All
              </button>
              <button
                type="button"
                className="chip"
                aria-pressed={onlySelected}
                onClick={() => show(true)}
              >
                Selected
              </button>
            </div>
          </div>
          {allTags.length > 0 && (
            <div className="field">
              <span className="field-label">Filter by tag</span>
              {/* biome-ignore lint/a11y/useSemanticElements: a fieldset draws its legend, and the caption is already above. */}
              <div role="group" aria-label="Tags" className="scope-pills">
                {allTags.map((tag) => (
                  <button
                    key={tag}
                    type="button"
                    className="chip chip-mono"
                    aria-pressed={tags.includes(tag)}
                    onClick={() => toggleTag(tag)}
                  >
                    {tags.includes(tag) && <Icon name="check" size={13} />}
                    {tag}
                  </button>
                ))}
              </div>
            </div>
          )}
          <div className="scope-actions">
            {filtering && shown > 0 && (
              <Button onClick={() => dispatch({ type: "select-only", shown: shownRows })}>
                Only these {shown}
              </Button>
            )}
            <Button
              onClick={() =>
                dispatch(
                  narrowed
                    ? { type: "select-shown", shown: shownRows }
                    : { type: "select-all", on: true },
                )
              }
            >
              Select all shown
            </Button>
            <Button onClick={() => dispatch({ type: "select-all", on: false })}>Select none</Button>
          </div>
        </div>
        <div
          className="scope-list"
          // biome-ignore lint/a11y/noNoninteractiveTabindex: a scrolling region must be reachable by keyboard.
          tabIndex={0}
        >
          <ul aria-describedby={errors.length > 0 ? "scope-error" : undefined}>
            {page.map(({ file: f, scenarios }) => {
              const check = fileCheck(selection, f);
              const chosenScenarios = selection[f.path];
              const count =
                chosenScenarios === true ? f.numberOfScenarios : (chosenScenarios?.length ?? 0);
              const failing = (f.problem?.length ?? 0) > 0;
              const expandable = (f.scenario ?? []).length > 0;
              const open = expandable && (narrowed || opened.has(f.path));
              const lines = problemLinesOf(validation, f.path);
              return [
                <li key={f.path} className="scope-file">
                  <input
                    type="checkbox"
                    aria-label={`${check === "some" ? "Some scenarios" : "Every scenario"} of ${f.path}`}
                    checked={check === "all"}
                    ref={(el) => {
                      if (el !== null) {
                        el.indeterminate = check === "some";
                      }
                    }}
                    onChange={() => dispatch({ type: "select-file", path: f.path })}
                  />
                  <button
                    type="button"
                    className="scope-file-toggle"
                    aria-expanded={expandable ? open : undefined}
                    disabled={!expandable}
                    onClick={() => toggleOpen(f.path)}
                  >
                    {expandable && (
                      <span className="scope-chevron">
                        <Icon name={open ? "chevron-up" : "chevron"} size={16} />
                      </span>
                    )}
                    <span className="scope-file-path">{f.path}</span>
                    <span
                      className={
                        failing ? "wizard-file-count wizard-file-failing" : "wizard-file-count"
                      }
                    >
                      {failing ? fileText(f) : `${count} of ${f.numberOfScenarios}`}
                      {failing && <Icon name="warning" size={14} />}
                    </span>
                  </button>
                </li>,
                ...(open
                  ? (f.scenario ?? [])
                      .filter((s) => scenarios.includes(s.name))
                      .map((s) => {
                        const { from, to } = scenarioLines(s);
                        const problems = lines.filter((l) => from <= l && l <= to).length;
                        const isRead = reading?.path === f.path && reading.name === s.name;
                        const scenarioTags = s.tags ?? [];
                        const more = scenarioTags.slice(TAGS_SHOWN);
                        return (
                          <li key={`${f.path}\n${s.name}`} className="scope-scenario-row">
                            <div className="scope-scenario-head">
                              <label className="scope-scenario">
                                <input
                                  type="checkbox"
                                  checked={scenarioChecked(selection, f, s.name)}
                                  onChange={() =>
                                    dispatch({
                                      type: "select-scenario",
                                      path: f.path,
                                      name: s.name,
                                    })
                                  }
                                />
                                <span className="scope-scenario-name">{s.name}</span>
                                {problems > 0 && (
                                  <span className="scope-scenario-problems">
                                    <Icon name="warning" size={14} />
                                    {plural(problems, "problem", "problems")}
                                  </span>
                                )}
                                {scenarioTags.slice(0, TAGS_SHOWN).map((tag) => (
                                  <span key={tag} className="tag">
                                    {tag}
                                  </span>
                                ))}
                                {more.length > 0 && (
                                  <span className="tag-more scope-tag-more" title={more.join(" ")}>
                                    +{more.length} more
                                    <span className="visually-hidden">
                                      {" "}
                                      tags: {more.join(", ")}
                                    </span>
                                  </span>
                                )}
                              </label>
                              <IconButton
                                icon="file"
                                label={`Read the scenario: ${s.name}`}
                                aria-expanded={isRead}
                                onClick={() =>
                                  setReading(isRead ? undefined : { path: f.path, name: s.name })
                                }
                              />
                            </div>
                            {isRead && (
                              <ScenarioReader
                                client={client}
                                project={project.name}
                                commit={state.commit}
                                revision={revision}
                                path={f.path}
                                from={from}
                                to={to}
                                problems={lines}
                                target={reading.target}
                              />
                            )}
                          </li>
                        );
                      })
                  : []),
              ];
            })}
          </ul>
          {rows.length === 0 && (
            <EmptyState icon="search" title="No scenario matches.">
              Change the search, the tags pressed or what Show keeps.
            </EmptyState>
          )}
        </div>
        {rows.length > PAGE && (
          <nav aria-label="Pages of files" className="scope-pager">
            <span>
              Files {first + 1} to {Math.min(first + PAGE, rows.length)} of {rows.length}. Search
              looks in all of them.
            </span>
            <span className="scope-actions">
              <Button disabled={first === 0} onClick={() => setOffset(first - PAGE)}>
                Previous
              </Button>
              <Button
                disabled={first + PAGE >= rows.length}
                onClick={() => setOffset(first + PAGE)}
              >
                Next files
              </Button>
            </span>
          </nav>
        )}
        <p className="wizard-files-total" aria-live="polite">
          {narrowed
            ? narrowedText(validation, selection, rows, { query, tags, onlySelected })
            : selectionText(selection, validation)}
        </p>
        {errors.length > 0 && (
          <ul id="scope-error" className="field-errors">
            {errors.map((e) => (
              <li key={e}>{e}</li>
            ))}
          </ul>
        )}
      </section>
      {chosen !== undefined && (
        <ProjectFileViewer
          key={`${chosen.path}@${state.commit ?? ""}`}
          client={client}
          project={project.name}
          commit={state.commit}
          path={chosen.path}
          revision={revision}
          problems={problemLinesOf(validation, chosen.path)}
          {...(chosen.line === undefined
            ? {}
            : { target: { path: chosen.path, line: chosen.line } })}
        />
      )}
      <ProblemList title="Problems" problems={blocking} onPick={pick} />
      <ProblemList
        title={`${plural(new Set(notices.map((n) => n.path)).size, "deselected file", "deselected files")} with problems, which do not stop this run`}
        problems={notices}
        onPick={pick}
      />
    </>
  );
}

interface ScenarioReaderProps {
  client: ApiClient;
  project: string;
  commit: string | undefined;
  revision: number;
  path: string;
  // The scenario's first and last line in its file.
  from: number;
  to: number;
  problems: readonly number[];
  // A new object focuses its line.
  target: (object & { line: number }) | undefined;
}

// The file is read when a scenario of it is opened, not before.
function ScenarioReader({
  client,
  project,
  commit,
  revision,
  path,
  from,
  to,
  problems,
  target,
}: ScenarioReaderProps): JSX.Element {
  const ref = useRef<HTMLDivElement>(null);
  const text = useResource([project, commit ?? "", revision, path].join("\n"), () =>
    client.readProjectFile(project, path, commit),
  );
  const ready = text.status === "ready";
  useEffect(() => {
    if (ready && target !== undefined) {
      ref.current?.querySelector<HTMLElement>(`#line-${target.line}`)?.focus();
    }
  }, [ready, target]);
  if (text.status !== "ready") {
    return (
      <p role="status" className="muted scope-reader-status">
        {text.status === "loading"
          ? "Loading the scenario…"
          : "The file could not be read. Check again."}
      </p>
    );
  }
  const lines = text.value
    .replace(/\n$/, "")
    .split("\n")
    .slice(from - 1, to);
  return (
    <div ref={ref} className="scope-reader">
      <p className="scope-reader-head wizard-mono">
        {path}, lines {from} to {to}
      </p>
      <div className="file-viewer-text scope-reader-text">
        <FileLines lines={lines} first={from} gherkin problems={problems} />
      </div>
    </div>
  );
}
