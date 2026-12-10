import { type JSX, useState } from "react";
import type { ApiClient } from "../api/client";
import { openProject } from "../api/open-project";
import type { Project } from "../api/types";
import { Banner } from "../components/banner";
import { Button } from "../components/button";
import { ErrorNotice } from "../components/error-notice";
import { FetchWarning } from "../components/fetch-warning";
import { FilterInput } from "../components/filter-input";
import { Icon } from "../components/icon";
import { useResource } from "../hooks/use-resource";
import { useRoute } from "../hooks/use-route";
import { plural } from "../lib/format";
import {
  filesSummary,
  fileText,
  filterFiles,
  firstFile,
  problemLines,
  problemLinesOf,
} from "../state/files";
import { FetchedAgo } from "./fetched-ago";
import { ProblemList } from "./problem-list";
import { ProjectFileViewer } from "./project-file-viewer";

interface ProjectFilesProps {
  client: ApiClient;
  project: Project;
}

// A Git project is fetched when its tab opens, so what it lists is the commit a run would read. A
// fetch that would discard preset files changed in Sauron waits for the user; undefined until then.
export function ProjectFiles({ client, project }: ProjectFilesProps): JSX.Element {
  const [attempt, setAttempt] = useState(0);
  const [discard, setDiscard] = useState(false);
  const { navigate } = useRoute();
  const git = project.kind === "git";
  const opened = useResource(`files:${project.name}:${attempt}:${discard}`, async () =>
    git && !discard && (await client.getProject(project.name)).presetsChanged === true
      ? undefined
      : openProject(client, project.name),
  );
  const fetchAgain = (): void => {
    setDiscard(false);
    setAttempt((a) => a + 1);
  };
  const [query, setQuery] = useState("");
  const [chosen, setChosen] = useState<string>();
  const [target, setTarget] = useState<{ path: string; line: number }>();

  if (opened.status !== "ready" || opened.value === undefined) {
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
          {opened.status === "ready" && (
            <p className="muted">Not fetched: the local preset files differ from the repository.</p>
          )}
        </div>
        <FetchWarning
          open={opened.status === "ready"}
          onFetch={() => setDiscard(true)}
          onCancel={() => navigate({ page: "project", name: project.name, tab: "presets" })}
        />
        {opened.status === "failed" && (
          <Button icon="retry" onClick={fetchAgain}>
            Try again
          </Button>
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
  return (
    <section className="project-panel" aria-labelledby="files-title">
      <div className="project-panel-head">
        <h2 id="files-title" className="project-panel-title">
          Files
        </h2>
        {git && (
          <p className="muted project-panel-lead">
            <code>{project.ref}</code> at <code title={commit}>{commit?.slice(0, 7)}</code>, fetched{" "}
            <FetchedAgo at={fetchedAt} />. New execution fetches again when it opens, and the
            execution runs that commit.
          </p>
        )}
        {git && (
          <Button icon="retry" onClick={fetchAgain}>
            Fetch again
          </Button>
        )}
      </div>
      <Banner kind={validation.state === "OK" ? "ok" : "invalid"}>
        {filesSummary(validation)}
      </Banner>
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
                      {!failing && (
                        <span className="project-file-valid">
                          <Icon name="check" size={13} />
                        </span>
                      )}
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
