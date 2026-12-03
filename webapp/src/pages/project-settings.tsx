import { type JSX, useId, useState } from "react";
import type { ApiClient } from "../api/client";
import type { Project } from "../api/types";
import { ErrorNotice } from "../components/error-notice";
import { Icon } from "../components/icon";
import { Link } from "../components/link";
import { useRoute } from "../hooks/use-route";
import { dateOf, plural } from "../lib/format";
import { isFinished } from "../state/execution";
import type { ExecutionList } from "../state/home";

interface ProjectSettingsProps {
  client: ApiClient;
  project: Project;
  executions: ExecutionList;
  // The project changed: read it again.
  onSaved: () => void;
}

export function ProjectSettings({
  client,
  project,
  executions,
  onSaved,
}: ProjectSettingsProps): JSX.Element {
  const refId = useId();
  const nameId = useId();
  const { navigate } = useRoute();
  const [ref, setRef] = useState(project.ref ?? "");
  const [typed, setTyped] = useState("");
  const [saving, setSaving] = useState(false);
  const [removing, setRemoving] = useState(false);
  const [saveError, setSaveError] = useState<unknown>();
  const [removeError, setRemoveError] = useState<unknown>();
  const running = executions.filter((e) => !isFinished(e.state));
  const git = project.kind === "git";

  const save = (): void => {
    setSaving(true);
    setSaveError(undefined);
    client.updateProject(project.name, ref.trim()).then(
      () => {
        setSaving(false);
        onSaved();
      },
      (error: unknown) => {
        setSaving(false);
        setSaveError(error);
      },
    );
  };

  const remove = (): void => {
    setRemoving(true);
    setRemoveError(undefined);
    client.removeProject(project.name).then(
      () => navigate({ page: "home" }),
      (error: unknown) => {
        setRemoving(false);
        setRemoveError(error);
      },
    );
  };

  return (
    <section className="project-panel" aria-labelledby="settings-title">
      <div className="project-panel-head">
        <h2 id="settings-title" className="project-panel-title">
          Source
        </h2>
        <p className="muted project-panel-lead">
          {git
            ? "Where this project comes from. Only the ref can change; each execution keeps the commit it ran."
            : "Where this project is. It is a folder in Sauron's home."}
        </p>
      </div>
      <dl className="project-facts">
        <div className="project-fact">
          <dt className="project-fact-term">Kind</dt>
          <dd className="project-fact-detail">
            <span className="kind-badge">
              <Icon name={git ? "branch" : "folder"} size={13} />
              {project.kind.toUpperCase()}
            </span>
          </dd>
        </div>
        {git ? (
          <>
            <div className="project-fact">
              <dt className="project-fact-term">URI</dt>
              <dd className="project-fact-detail wizard-mono">{project.uri}</dd>
            </div>
            <div className="project-fact">
              <dt className="project-fact-term">
                <label htmlFor={refId}>Ref</label>
              </dt>
              <dd className="project-fact-detail project-ref">
                <input
                  id={refId}
                  type="text"
                  className="input input-mono"
                  value={ref}
                  autoComplete="off"
                  onChange={(e) => setRef(e.target.value)}
                />
                <button
                  type="button"
                  className="button"
                  disabled={saving || ref.trim() === "" || ref.trim() === project.ref}
                  onClick={save}
                >
                  Save ref
                </button>
              </dd>
            </div>
            {project.subPath !== undefined && project.subPath !== "" && (
              <div className="project-fact">
                <dt className="project-fact-term">Sub-path</dt>
                <dd className="project-fact-detail wizard-mono">{project.subPath}</dd>
              </div>
            )}
            {project.addedAt !== undefined && (
              <div className="project-fact">
                <dt className="project-fact-term">Added</dt>
                <dd className="project-fact-detail">
                  <time dateTime={project.addedAt}>{dateOf(project.addedAt)}</time>
                </dd>
              </div>
            )}
          </>
        ) : (
          <div className="project-fact">
            <dt className="project-fact-term">Folder</dt>
            <dd className="project-fact-detail wizard-mono">{project.path}</dd>
          </div>
        )}
      </dl>
      {saveError !== undefined && <ErrorNotice error={saveError} />}
      <section className="project-remove" aria-labelledby="remove-title">
        <h2 id="remove-title" className="project-panel-title">
          Remove <span className="stop-title-name">{project.name}</span>
        </h2>
        <p>
          {git
            ? "Removing deletes the project's clone from Sauron's home, together with its "
            : "Removing deletes the project's folder from Sauron's home, files included, together with its "}
          <strong>{plural(executions.length, "execution", "executions")}</strong> and their reports.
          {git ? " The repository itself is not touched, and the project can be added again." : ""}
        </p>
        {running.length > 0 && (
          <p role="status" className="project-running">
            <span className="badge badge-running">
              <span aria-hidden="true" className="badge-dot" />
              RUNNING
            </span>
            <span>
              {plural(running.length, "execution is", "executions are")} still running:{" "}
              {running.map((e, i) => (
                <span key={e.id}>
                  {i > 0 && ", "}
                  <Link to={{ page: "execution", executionId: e.id }}>{e.name}</Link>
                </span>
              ))}
              . The project can be removed once{" "}
              {running.length === 1 ? "it finishes" : "they finish"} or{" "}
              {running.length === 1 ? "is" : "are"} stopped.
            </span>
          </p>
        )}
        <div className="field">
          <label htmlFor={nameId} className="stop-label">
            Type <strong className="stop-name">{project.name}</strong> to confirm
          </label>
          <input
            id={nameId}
            className="input stop-input"
            autoComplete="off"
            disabled={running.length > 0}
            value={typed}
            onChange={(e) => setTyped(e.target.value)}
          />
        </div>
        {removeError !== undefined && <ErrorNotice error={removeError} />}
        <div>
          <button
            type="button"
            className="button button-danger"
            disabled={running.length > 0 || typed !== project.name || removing}
            onClick={remove}
          >
            <Icon name="trash" />
            Remove project
          </button>
        </div>
      </section>
    </section>
  );
}
