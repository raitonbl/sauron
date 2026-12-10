import { type JSX, useId, useState } from "react";
import type { ApiClient } from "../api/client";
import type { Project } from "../api/types";
import { Button } from "../components/button";
import { ErrorNotice } from "../components/error-notice";
import { Icon } from "../components/icon";
import { Link } from "../components/link";
import { StateBadge } from "../components/state-badge";
import { useRoute } from "../hooks/use-route";
import { plural } from "../lib/format";
import { dayTime } from "../lib/history";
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
  // Why Remove is not available yet; undefined once it is.
  const locked =
    running.length > 0
      ? `Locked while ${plural(running.length, "execution runs", "executions run")}`
      : typed !== project.name
        ? "Type the project's name to unlock"
        : undefined;
  const added = project.addedAt !== undefined && (
    <div className="project-fact">
      <dt className="project-fact-term">{git ? "Added" : "Found"}</dt>
      <dd className="project-fact-detail">
        <time dateTime={project.addedAt}>{dayTime(project.addedAt)}</time>
      </dd>
    </div>
  );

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
            : "A folder in Sauron's home with an index file. Sauron found it on its own; there is no repository and no ref."}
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
                <Button
                  disabled={saving || ref.trim() === "" || ref.trim() === project.ref}
                  onClick={save}
                >
                  Save ref
                </Button>
              </dd>
            </div>
            {project.subPath !== undefined && project.subPath !== "" && (
              <div className="project-fact">
                <dt className="project-fact-term">Sub-path</dt>
                <dd className="project-fact-detail wizard-mono">{project.subPath}</dd>
              </div>
            )}
            {added}
          </>
        ) : (
          <>
            <div className="project-fact">
              <dt className="project-fact-term">Folder</dt>
              <dd className="project-fact-detail wizard-mono">{project.path}</dd>
            </div>
            {added}
          </>
        )}
      </dl>
      {saveError !== undefined && <ErrorNotice error={saveError} />}
      <section className="project-remove" aria-labelledby="remove-title">
        <h2 id="remove-title" className="project-panel-title">
          Remove <span className="modal-subject">{project.name}</span>
        </h2>
        <p>
          {git ? (
            "Removing deletes the project's clone from Sauron's home, together with its "
          ) : (
            <>
              Removing deletes the folder <code>{project.path}</code>, files included, together with
              its{" "}
            </>
          )}
          <strong>{plural(executions.length, "execution", "executions")}</strong> and their reports.
          {git
            ? " The repository itself is not touched, and the project can be added again."
            : " There is no repository to add it back from."}
        </p>
        {running.length > 0 && (
          <p role="status" className="project-running">
            <StateBadge state="RUNNING" />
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
        <div className="project-confirm">
          <div className="field">
            <label htmlFor={nameId}>
              Type <strong className="wizard-mono">{project.name}</strong> to confirm
            </label>
            <input
              id={nameId}
              type="text"
              className="input input-mono project-confirm-input"
              autoComplete="off"
              disabled={running.length > 0}
              value={typed}
              onChange={(e) => setTyped(e.target.value)}
            />
          </div>
          <Button
            variant="destructive"
            icon="trash"
            locked={locked}
            disabled={removing}
            onClick={remove}
          >
            Remove project
          </Button>
        </div>
        {removeError !== undefined && <ErrorNotice error={removeError} />}
      </section>
      {git && (
        <p className="muted project-retention">
          A local project is removed the same way, and that deletes its folder in Sauron's home,
          files included.
        </p>
      )}
    </section>
  );
}
