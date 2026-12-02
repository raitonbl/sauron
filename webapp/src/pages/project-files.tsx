import { type JSX, useState } from "react";
import type { ApiClient } from "../api/client";
import { openProject } from "../api/open-project";
import type { Project } from "../api/types";
import { ErrorNotice } from "../components/error-notice";
import { FilterInput } from "../components/filter-input";
import { Icon } from "../components/icon";
import { useResource } from "../hooks/use-resource";
import { plural, timeOfDay } from "../lib/format";
import {
  filesSummary,
  fileText,
  filterFiles,
  firstFile,
  problemLines,
  problemLinesOf,
} from "../state/files";
import { ProblemList } from "./problem-list";
import { ProjectFileViewer } from "./project-file-viewer";

interface ProjectFilesProps {
  client: ApiClient;
  project: Project;
}

// A Git project is fetched when its tab opens, so what it lists is the commit a run would read.
export function ProjectFiles({ client, project }: ProjectFilesProps): JSX.Element {
  const [attempt, setAttempt] = useState(0);
  const opened = useResource(`files:${project.name}:${attempt}`, () =>
    openProject(client, project.name),
  );
  const [query, setQuery] = useState("");
  const [chosen, setChosen] = useState<string>();
  const [target, setTarget] = useState<{ path: string; line: number }>();
  const git = project.kind === "git";

  if (opened.status !== "ready") {
    return (
      <section className="project-panel" aria-labelledby="files-title">
        <h2 id="files-title" className="project-panel-title">
          Files
        </h2>
        <div role="status">
          {opened.status === "loading" && (
            <p className="muted">{git ? "Fetching the project…" : "Reading the project…"}</p>
          )}
          {opened.status === "failed" && <ErrorNotice error={opened.error} alert={false} />}
        </div>
        {opened.status === "failed" && (
          <button type="button" className="button" onClick={() => setAttempt((a) => a + 1)}>
            Try again
          </button>
        )}
      </section>
    );
  }

  const { validation, commit, fetchedAt } = opened.value;
  const files = filterFiles(validation, query);
  const all = validation.feature ?? [];
  // The chosen file, while a new fetch still lists it; else the one to open first.
  const shown = all.some((f) => f.path === chosen) ? chosen : firstFile(validation);
  const problems = problemLines(validation);
  const ok = validation.state === "OK";
  return (
    <section className="project-panel" aria-labelledby="files-title">
      <div className="project-panel-head">
        <h2 id="files-title" className="project-panel-title">
          Files
        </h2>
        {git && (
          <p className="muted project-panel-lead">
            <code>{project.ref}</code> at <code title={commit}>{commit?.slice(0, 7)}</code>, fetched
            at {timeOfDay(new Date(fetchedAt).toISOString())}. New execution fetches again when it
            opens, and the execution runs that commit.
          </p>
        )}
        {git && (
          <button type="button" className="button" onClick={() => setAttempt((a) => a + 1)}>
            Fetch again
          </button>
        )}
      </div>
      <div className="wizard-status" role="status">
        <span className={ok ? "wizard-status-badge" : "wizard-status-badge wizard-status-invalid"}>
          {validation.state}
        </span>
        <span className="wizard-status-text">{filesSummary(validation)}</span>
      </div>
      <div className="wizard-files-layout">
        <section className="wizard-files" aria-label="Files of the project">
          <FilterInput
            label="Filter files"
            value={query}
            onChange={setQuery}
            placeholder="release"
          />
          <ul className="wizard-file-list">
            {files.map((f) => {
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
                      {fileText(f)}
                    </span>
                  </button>
                </li>
              );
            })}
          </ul>
          {files.length === 0 && <p className="muted">No file matches the filter.</p>}
          <p className="wizard-files-total">{plural(all.length, "file", "files")}</p>
        </section>
        {shown !== undefined && (
          <ProjectFileViewer
            // A new file starts loading at once, never showing the last one's lines.
            key={`${shown}@${commit ?? ""}@${fetchedAt}`}
            client={client}
            project={project.name}
            commit={commit}
            path={shown}
            revision={fetchedAt}
            problems={problemLinesOf(validation, shown)}
            target={target}
          />
        )}
      </div>
      <ProblemList
        title="Problems"
        problems={problems}
        onPick={(p) => {
          setChosen(p.path);
          setTarget(p.line === undefined ? undefined : { path: p.path, line: p.line });
        }}
      />
    </section>
  );
}
