import { type JSX, useEffect, useState } from "react";
import { type ApiClient, isApiError } from "../api/client";
import type { Project, ProjectParameter } from "../api/types";
import { ErrorNotice } from "../components/error-notice";
import { useResource } from "../hooks/use-resource";
import { plural } from "../lib/format";
import { parameterText } from "../lib/parameter-schema";

interface ProjectParametersProps {
  client: ApiClient;
  project: Project;
}

// The value saved for every execution; "" for none.
function saved(p: ProjectParameter): string {
  return p.value ?? "";
}

const BOOLEAN_LABELS: Readonly<Record<string, string>> = { true: "yes", false: "no" };

export function ProjectParameters({ client, project }: ProjectParametersProps): JSX.Element {
  // Bumped after a save, so that the list is read again.
  const [reads, setReads] = useState(0);
  const parameters = useResource(`parameters:${project.name}:${reads}`, () =>
    client.listProjectParameters(project.name),
  );
  return (
    <section className="project-panel" aria-labelledby="parameters-title">
      <div className="project-panel-head">
        <h2 id="parameters-title" className="project-panel-title">
          Parameters
        </h2>
        <p className="muted project-panel-lead">
          Defined in the index. A shared value fills in every new execution; a change made while
          creating an execution is for that execution only.{" "}
          {project.kind === "git"
            ? "Shared values saved here are kept with the clone, over the repository's values file."
            : "Shared values saved here are written to the project's values file."}{" "}
          Nothing here is a secret.
        </p>
      </div>
      <div role="status">
        {parameters.status === "loading" && <p className="muted">Loading the parameters…</p>}
        {parameters.status === "failed" && <ErrorNotice error={parameters.error} alert={false} />}
      </div>
      {parameters.status === "ready" && parameters.value.items.length === 0 && (
        <p className="muted">No scenario of this project uses a parameter.</p>
      )}
      {parameters.status === "ready" && parameters.value.items.length > 0 && (
        <SharedValues
          client={client}
          project={project}
          parameters={parameters.value.items}
          onSaved={() => setReads((n) => n + 1)}
        />
      )}
      <CustomTypes client={client} project={project} />
    </section>
  );
}

interface SharedValuesProps extends ProjectParametersProps {
  parameters: readonly ProjectParameter[];
  onSaved: () => void;
}

function SharedValues({ client, project, parameters, onSaved }: SharedValuesProps): JSX.Element {
  const [drafts, setDrafts] = useState<Record<string, string>>({});
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<unknown>();
  useEffect(() => {
    setDrafts(Object.fromEntries(parameters.map((p) => [p.name, saved(p)])));
  }, [parameters]);
  const changes = Object.fromEntries(
    parameters
      .filter((p) => (drafts[p.name] ?? saved(p)).trim() !== saved(p))
      .map((p) => {
        const draft = (drafts[p.name] ?? "").trim();
        return [p.name, draft === "" ? null : draft];
      }),
  );
  const changed = Object.keys(changes).length > 0;
  const fieldErrors = new Map(
    isApiError(error)
      ? (error.body.detail ?? [])
          .filter((d) => d.field.startsWith("values."))
          .map((d) => [d.field.slice("values.".length), d.reason])
      : [],
  );

  const save = (): void => {
    setSaving(true);
    setError(undefined);
    client.saveProjectValues(project.name, changes).then(
      () => {
        setSaving(false);
        onSaved();
      },
      (e: unknown) => {
        setSaving(false);
        setError(e);
      },
    );
  };

  return (
    <>
      <table className="project-parameters">
        <thead>
          <tr>
            <th scope="col" className="project-cell project-cell-head">
              Name
            </th>
            <th scope="col" className="project-cell project-cell-head">
              Description
            </th>
            <th scope="col" className="project-cell project-cell-head">
              Shared value
            </th>
          </tr>
        </thead>
        <tbody>
          {parameters.map((p) => {
            const id = `shared-${p.name}`;
            const reason = fieldErrors.get(p.name);
            return (
              <tr key={p.name}>
                <th scope="row" className="project-cell project-cell-name wizard-mono">
                  <label htmlFor={id}>{p.name}</label>
                </th>
                <td className="project-cell">
                  {p.description}
                  <span className="muted project-parameter-used">
                    {p.description === undefined ? "" : " "}
                    Used in {plural(p.numberOfScenarios, "scenario", "scenarios")}.
                  </span>
                </td>
                <td className="project-cell">
                  <SharedValueInput
                    id={id}
                    parameter={p}
                    value={drafts[p.name] ?? saved(p)}
                    invalid={reason !== undefined}
                    onChange={(v) => setDrafts((d) => ({ ...d, [p.name]: v }))}
                  />
                  {reason !== undefined && (
                    <p id={`${id}-error`} className="field-errors" role="alert">
                      {reason}
                    </p>
                  )}
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
      <div className="project-values-actions">
        <button
          type="button"
          className="button button-primary"
          disabled={saving || !changed}
          onClick={save}
        >
          Save shared values
        </button>
        <button
          type="button"
          className="button"
          disabled={saving || !changed}
          onClick={() => {
            setError(undefined);
            setDrafts(Object.fromEntries(parameters.map((p) => [p.name, saved(p)])));
          }}
        >
          Discard changes
        </button>
      </div>
      {error !== undefined && fieldErrors.size === 0 && <ErrorNotice error={error} />}
    </>
  );
}

interface SharedValueInputProps {
  id: string;
  parameter: ProjectParameter;
  value: string;
  invalid: boolean;
  onChange: (value: string) => void;
}

// Empty is no shared value: the execution asks for one, or takes the default.
function SharedValueInput({
  id,
  parameter,
  value,
  invalid,
  onChange,
}: SharedValueInputProps): JSX.Element {
  const { schema } = parameter;
  const described = invalid ? { "aria-invalid": true, "aria-describedby": `${id}-error` } : {};
  const choices =
    schema.enum?.map(parameterText) ?? (schema.type === "boolean" ? ["true", "false"] : undefined);
  const empty =
    parameter.default === undefined
      ? "No shared value"
      : `No shared value (default ${parameter.default})`;
  if (choices !== undefined) {
    return (
      <select
        id={id}
        {...described}
        className="input input-mono"
        value={value}
        onChange={(e) => onChange(e.target.value)}
      >
        <option value="">{empty}</option>
        {choices.map((v) => (
          <option key={v} value={v}>
            {schema.type === "boolean" ? (BOOLEAN_LABELS[v] ?? v) : v}
          </option>
        ))}
      </select>
    );
  }
  return (
    <input
      id={id}
      {...described}
      type="text"
      inputMode={
        schema.type === "integer" ? "numeric" : schema.type === "number" ? "decimal" : undefined
      }
      className="input input-mono"
      autoComplete="off"
      placeholder={empty}
      value={value}
      onChange={(e) => onChange(e.target.value)}
    />
  );
}

function CustomTypes({ client, project }: ProjectParametersProps): JSX.Element {
  const resource = useResource(`types:${project.name}`, () =>
    client.listProjectTypes(project.name),
  );
  const types = resource.status === "ready" ? resource.value.items : [];
  return (
    <section className="project-panel" aria-labelledby="types-title">
      <div className="project-panel-head">
        <h3 id="types-title" className="project-panel-title">
          Custom types
        </h3>
        <p className="muted project-panel-lead">
          Defined in the index. A type here wins over the configuration's type of the same name.
        </p>
      </div>
      <div role="status">
        {resource.status === "loading" && <p className="muted">Loading the custom types…</p>}
        {resource.status === "failed" && <ErrorNotice error={resource.error} alert={false} />}
      </div>
      {resource.status === "ready" && types.length === 0 && (
        <p className="muted">This project's index defines no custom type.</p>
      )}
      {types.length > 0 && (
        <table className="project-parameters">
          <thead>
            <tr>
              <th scope="col" className="project-cell project-cell-head">
                Name
              </th>
              <th scope="col" className="project-cell project-cell-head">
                Description
              </th>
              <th scope="col" className="project-cell project-cell-head">
                Schema
              </th>
            </tr>
          </thead>
          <tbody>
            {types.map((t) => (
              <tr key={t.name}>
                <th scope="row" className="project-cell project-cell-name wizard-mono">
                  {t.name}
                </th>
                <td className="project-cell">
                  {t.description}
                  {t.examples !== undefined && t.examples.length > 0 && (
                    <span className="muted project-parameter-used">
                      {t.description === undefined ? "" : " "}
                      Examples: {t.examples.join(", ")}.
                    </span>
                  )}
                </td>
                <td className="project-cell wizard-mono">{JSON.stringify(t.schema)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </section>
  );
}
