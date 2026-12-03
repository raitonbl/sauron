import { type JSX, useEffect, useMemo, useRef, useState } from "react";
import type { ApiClient } from "../api/client";
import type { Project, ValidationFeature } from "../api/types";
import { FilterInput } from "../components/filter-input";
import { Icon } from "../components/icon";
import { useResource } from "../hooks/use-resource";
import { plural, timeOfDay } from "../lib/format";
import {
  featuresOf,
  fileCheck,
  fileText,
  type ProblemLine,
  problemLinesOf,
  type ScenarioBlock,
  scenarioBlocks,
  scenarioChecked,
  scopeProblems,
  scopeRows,
  scopeSummary,
  selectionText,
} from "../state/files";
import { errorsUnder, MAX_DESCRIPTION, type WizardAction, type WizardState } from "../state/wizard";
import { NewExecutionField } from "./new-execution-field";
import { ProblemList } from "./problem-list";
import { FileLines, ProjectFileViewer } from "./project-file-viewer";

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
          One row per scenario, grouped by file. Search or filter by tag, tick what should run, and
          open a scenario to read it.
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
  const [tags, setTags] = useState<readonly string[]>([]);
  const [opened, setOpened] = useState<ReadonlySet<string>>(new Set());
  // The scenario read, and the problem line to focus in it.
  const [reading, setReading] = useState<{
    path: string;
    name: string;
    target?: object & { line: number };
  }>();
  // A problem no scenario holds, shown in its whole file.
  const [chosen, setChosen] = useState<{ path: string; line: number | undefined }>();
  const features = featuresOf(validation);
  // The files' text gives each scenario its tags and its lines.
  const texts = useResource(
    [project.name, state.commit ?? "", revision, ...features.map((f) => f.path)].join("\n"),
    () => readAll(client, project.name, state.commit, features),
  );
  const blocks = useMemo(() => {
    const out = new Map<string, readonly ScenarioBlock[]>();
    for (const f of featuresOf(validation)) {
      const text = texts.status === "ready" ? texts.value.get(f.path) : undefined;
      if (text !== undefined) {
        out.set(f.path, scenarioBlocks(text, f));
      }
    }
    return out;
  }, [texts, validation]);
  const allTags = [...new Set([...blocks.values()].flat().flatMap((b) => b.tags))].sort();
  const { blocking, notices } = scopeProblems(validation, selection);
  const ok = blocking.length === 0;
  const rows = scopeRows(validation, query, tags, (path) => blocks.get(path));
  const filtering = query.trim() !== "" || tags.length > 0;
  const pick = (p: ProblemLine): void => {
    const block =
      p.line === undefined
        ? undefined
        : blocks
            .get(p.path)
            ?.find((b) => p.line !== undefined && b.from <= p.line && p.line <= b.to);
    if (block === undefined || p.line === undefined) {
      setChosen({ path: p.path, line: p.line });
      return;
    }
    setChosen(undefined);
    setQuery("");
    setTags([]);
    setOpened((was) => new Set([...was, p.path]));
    setReading({ path: p.path, name: block.name, target: { line: p.line } });
  };
  const toggleOpen = (path: string): void =>
    setOpened((was) => {
      const next = new Set(was);
      if (!next.delete(path)) {
        next.add(path);
      }
      return next;
    });
  const toggleTag = (tag: string): void =>
    setTags((was) => (was.includes(tag) ? was.filter((t) => t !== tag) : [...was, tag]));
  const selectShown = (): void => {
    if (!filtering) {
      dispatch({ type: "select-all", on: true });
      return;
    }
    for (const { file, scenarios } of rows) {
      if (scenarios.length === (file.scenario ?? []).length) {
        if (fileCheck(selection, file) !== "all") {
          dispatch({ type: "select-file", path: file.path });
        }
        continue;
      }
      for (const name of scenarios) {
        if (!scenarioChecked(selection, file, name)) {
          dispatch({ type: "select-scenario", path: file.path, name });
        }
      }
    }
  };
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
      <section className="scope-panel" aria-label="Scope of the execution">
        <div className="scope-tools">
          <FilterInput
            label="Search"
            value={query}
            onChange={setQuery}
            placeholder="scenario or file"
            grow
          />
          {allTags.length > 0 && (
            <fieldset className="scope-tags">
              <legend className="visually-hidden">Tags</legend>
              {allTags.map((tag) => (
                <button
                  key={tag}
                  type="button"
                  className="scope-tag"
                  aria-pressed={tags.includes(tag)}
                  onClick={() => toggleTag(tag)}
                >
                  {tag}
                </button>
              ))}
            </fieldset>
          )}
          <div className="scope-actions">
            <button type="button" className="button" onClick={selectShown}>
              Select shown
            </button>
            <button
              type="button"
              className="button"
              onClick={() => dispatch({ type: "select-all", on: false })}
            >
              Clear
            </button>
          </div>
        </div>
        <div
          className="scope-list"
          // biome-ignore lint/a11y/noNoninteractiveTabindex: a scrolling region must be reachable by keyboard.
          tabIndex={0}
        >
          <ul aria-describedby={errors.length > 0 ? "scope-error" : undefined}>
            {rows.map(({ file: f, scenarios }) => {
              const check = fileCheck(selection, f);
              const chosenScenarios = selection[f.path];
              const count =
                chosenScenarios === true ? f.numberOfScenarios : (chosenScenarios?.length ?? 0);
              const failing = (f.problem?.length ?? 0) > 0;
              const expandable = (f.scenario ?? []).length > 0;
              const open = expandable && (filtering || opened.has(f.path));
              const fileBlocks = blocks.get(f.path);
              const lines = problemLinesOf(validation, f.path);
              return [
                <li key={f.path} className="scope-file">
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
                    </span>
                  </button>
                </li>,
                ...(open
                  ? scenarios.map((name) => {
                      const block = fileBlocks?.find((b) => b.name === name);
                      const problems =
                        block === undefined
                          ? 0
                          : lines.filter((l) => block.from <= l && l <= block.to).length;
                      const isRead = reading?.path === f.path && reading.name === name;
                      return (
                        <li key={`${f.path}\n${name}`} className="scope-scenario-row">
                          <div className="scope-scenario-head">
                            <label className="scope-scenario">
                              <input
                                type="checkbox"
                                checked={scenarioChecked(selection, f, name)}
                                onChange={() =>
                                  dispatch({ type: "select-scenario", path: f.path, name })
                                }
                              />
                              <span className="scope-scenario-name">{name}</span>
                              {problems > 0 && (
                                <span className="scope-scenario-problems">
                                  {plural(problems, "problem", "problems")}
                                </span>
                              )}
                              {block?.tags.map((tag) => (
                                <span key={tag} className="scope-scenario-tag">
                                  {tag}
                                </span>
                              ))}
                            </label>
                            <button
                              type="button"
                              className="scope-read"
                              aria-expanded={isRead}
                              aria-label={`Read the scenario: ${name}`}
                              onClick={() =>
                                setReading(isRead ? undefined : { path: f.path, name })
                              }
                            >
                              <Icon name="file" size={18} />
                            </button>
                          </div>
                          {isRead && (
                            <ScenarioReader
                              path={f.path}
                              text={texts.status === "ready" ? texts.value.get(f.path) : undefined}
                              loading={texts.status === "loading"}
                              block={block}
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
          {rows.length === 0 && <p className="muted scope-empty">No scenario matches.</p>}
        </div>
        <p className="wizard-files-total" aria-live="polite">
          {selectionText(selection, validation)}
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
        notice
      />
    </>
  );
}

// Each feature file's text, by path; a file that does not read is left out.
async function readAll(
  client: ApiClient,
  project: string,
  commit: string | undefined,
  features: readonly ValidationFeature[],
): Promise<ReadonlyMap<string, string>> {
  const read = await Promise.all(
    features.map((f) =>
      client.readProjectFile(project, f.path, commit).then(
        (text): [string, string] | undefined => [f.path, text],
        () => undefined,
      ),
    ),
  );
  return new Map(read.filter((r) => r !== undefined));
}

interface ScenarioReaderProps {
  path: string;
  text: string | undefined;
  loading: boolean;
  block: ScenarioBlock | undefined;
  problems: readonly number[];
  // A new object focuses its line.
  target: (object & { line: number }) | undefined;
}

function ScenarioReader({
  path,
  text,
  loading,
  block,
  problems,
  target,
}: ScenarioReaderProps): JSX.Element {
  const ref = useRef<HTMLDivElement>(null);
  const ready = text !== undefined && block !== undefined;
  useEffect(() => {
    if (ready && target !== undefined) {
      ref.current?.querySelector<HTMLElement>(`#line-${target.line}`)?.focus();
    }
  }, [ready, target]);
  if (!ready) {
    return (
      <p role="status" className="muted scope-reader-status">
        {loading ? "Loading the scenario…" : "The file could not be read. Check again."}
      </p>
    );
  }
  const lines = text
    .replace(/\n$/, "")
    .split("\n")
    .slice(block.from - 1, block.to);
  return (
    <div ref={ref} className="scope-reader">
      <p className="scope-reader-head wizard-mono">
        {path}, lines {block.from} to {block.to}
      </p>
      <div className="file-viewer-text scope-reader-text">
        <FileLines lines={lines} first={block.from} gherkin problems={problems} />
      </div>
    </div>
  );
}
