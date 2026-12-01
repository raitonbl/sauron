import { type JSX, useEffect, useRef, useState } from "react";
import type { ApiClient } from "../api/client";
import type { Validation } from "../api/types";
import { FilterInput } from "../components/filter-input";
import { Icon } from "../components/icon";
import { plural } from "../lib/format";
import {
  featureText,
  filesSummary,
  filterFeatures,
  firstFile,
  problemLines,
  problemLinesOf,
} from "../state/wizard";
import { NewExecutionFileViewer } from "./new-execution-file-viewer";

interface NewExecutionFilesProps {
  client: ApiClient;
  collection: string;
  validation: Validation;
  busy: boolean;
  revision: number;
  onCheck: () => void;
}

export function NewExecutionFiles({
  client,
  collection,
  validation,
  busy,
  revision,
  onCheck,
}: NewExecutionFilesProps): JSX.Element {
  const [query, setQuery] = useState("");
  const [chosen, setChosen] = useState<string>();
  const [target, setTarget] = useState<{ path: string; line: number }>();
  const features = filterFeatures(validation, query);
  const all = validation.feature ?? [];
  // The chosen file, while Check again still lists it; else the one to open first.
  const shown = all.some((f) => f.path === chosen) ? chosen : firstFile(validation);
  const problems = problemLines(validation);
  const ok = validation.state === "OK";
  // Check again is gone once the files are OK: focus goes to the status in its place.
  const status = useRef<HTMLDivElement>(null);
  const wasOk = useRef(ok);
  useEffect(() => {
    if (ok && !wasOk.current) {
      status.current?.focus();
    }
    wasOk.current = ok;
  }, [ok]);
  return (
    <div className="wizard-body">
      <div className="wizard-status" role="status" tabIndex={-1} ref={status}>
        <span className={ok ? "wizard-status-badge" : "wizard-status-badge wizard-status-invalid"}>
          {validation.state}
        </span>
        <span className="wizard-status-text">{filesSummary(validation)}</span>
        {!ok && (
          <button
            type="button"
            className="button wizard-status-check"
            aria-disabled={busy}
            onClick={() => busy || onCheck()}
          >
            Check again
          </button>
        )}
      </div>
      <div className="wizard-files-layout">
        <section className="wizard-files" aria-label="Files of the collection">
          <FilterInput
            label="Filter files"
            value={query}
            onChange={setQuery}
            placeholder="release"
          />
          <p className="wizard-files-root wizard-mono" title={collection}>
            <Icon name="folder" size={16} />
            <span>{collection}</span>
          </p>
          <ul className="wizard-file-list">
            {features.map((f) => {
              const failing = (f.problem?.length ?? 0) > 0;
              return (
                <li key={f.path}>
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
                      {featureText(f)}
                    </span>
                  </button>
                </li>
              );
            })}
          </ul>
          {features.length === 0 && <p className="muted">No file matches the filter.</p>}
          <p className="wizard-files-total">{plural(all.length, "file", "files")}</p>
        </section>
        {shown !== undefined && (
          <NewExecutionFileViewer
            // A new file starts loading at once, never showing the last one's lines.
            key={shown}
            client={client}
            collection={collection}
            path={shown}
            revision={revision}
            problems={problemLinesOf(validation, shown)}
            target={target}
          />
        )}
      </div>
      {problems.length > 0 && (
        <section className="wizard-problems" aria-labelledby="wizard-problems">
          <h3 id="wizard-problems" className="wizard-problems-title">
            <Icon name="warning" />
            Problems
          </h3>
          <ul>
            {problems.map((p) => (
              <li key={`${p.type} ${p.where} ${p.reason}`}>
                <button
                  type="button"
                  className="wizard-problem"
                  onClick={() => {
                    setChosen(p.path);
                    setTarget(p.line === undefined ? undefined : { path: p.path, line: p.line });
                  }}
                >
                  <span className="wizard-problem-type">{p.type}</span>
                  <span className="wizard-problem-where">{p.where}</span>
                  <span className="wizard-problem-reason">{p.reason}</span>
                </button>
              </li>
            ))}
          </ul>
        </section>
      )}
    </div>
  );
}
