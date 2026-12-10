import { type JSX, useState } from "react";
import type { ApiClient } from "../api/client";
import type { Project, ProjectParameter } from "../api/types";
import { Banner } from "../components/banner";
import { Button } from "../components/button";
import { EmptyState } from "../components/empty-state";
import { ErrorNotice } from "../components/error-notice";
import { Link } from "../components/link";
import { useResource } from "../hooks/use-resource";
import { plural } from "../lib/format";
import { parameterText } from "../lib/parameter-schema";
import { valueSourceText } from "../lib/preset";
import { fieldErrorsOf, valueChanges } from "../lib/project";

interface ProjectParametersProps {
  client: ApiClient;
  project: Project;
}

// The value saved for every execution; "" for none.
function saved(p: ProjectParameter): string {
  return p.value ?? "";
}

function draftsOf(parameters: readonly ProjectParameter[]): Record<string, string> {
  return Object.fromEntries(parameters.map((p) => [p.name, saved(p)]));
}

// Whether an execution must give it a value, and the scenarios that read it.
function usageText(p: ProjectParameter): string {
  return `${p.required === true ? "Required. " : ""}Used in ${plural(p.numberOfScenarios, "scenario", "scenarios")}.`;
}

const BOOLEAN_LABELS: Readonly<Record<string, string>> = { true: "yes", false: "no" };

export function ProjectParameters({ client, project }: ProjectParametersProps): JSX.Element {
  // Bumped after a save, so that the list is read again.
  const [reads, setReads] = useState(0);
  const [editing, setEditing] = useState(false);
  const [savedNow, setSavedNow] = useState(false);
  const resource = useResource(`parameters:${project.name}:${reads}`, () =>
    client.listProjectParameters(project.name),
  );
  const parameters = resource.status === "ready" ? resource.value.items : [];
  return (
    <section className="params-panel" aria-labelledby="parameters-title">
      {savedNow && (
        <Banner kind="success" onDismiss={() => setSavedNow(false)}>
          Shared values saved.
        </Banner>
      )}
      <div className="params-head">
        <div className="params-head-text">
          <h2 id="parameters-title" className="params-title">
            Parameters
          </h2>
          {editing ? (
            <p className="params-lead">
              Defined in index.yaml. A shared value fills in every new execution. Presets, which
              replace it for the scenarios that name them, are edited in the{" "}
              <Link to={{ page: "project", name: project.name, tab: "presets" }}>Presets tab</Link>.{" "}
              {project.kind === "git"
                ? "Values saved here are kept with the clone, over the repository's files."
                : "Values saved here are written to the project's values file."}{" "}
              Nothing here is a secret.
            </p>
          ) : (
            <p className="params-lead">
              Defined in index.yaml. Shared values come from values.yaml and fill in a new
              execution. Nothing here is a secret.
            </p>
          )}
        </div>
        {parameters.length > 0 && !editing && (
          <Button
            onClick={() => {
              setSavedNow(false);
              setEditing(true);
            }}
          >
            Edit values
          </Button>
        )}
      </div>
      <div role="status">
        {resource.status === "loading" && <p className="muted">Loading the parameters…</p>}
        {resource.status === "failed" && <ErrorNotice error={resource.error} alert={false} />}
      </div>
      {resource.status === "ready" && parameters.length === 0 && (
        <EmptyState icon="sliders" title="No parameters">
          The project's index declares no parameter, and no scenario reads one.
        </EmptyState>
      )}
      {parameters.length > 0 && !editing && <ParameterValues parameters={parameters} />}
      {parameters.length > 0 && editing && (
        <SharedValues
          client={client}
          project={project}
          parameters={parameters}
          onDiscard={() => setEditing(false)}
          onSaved={() => {
            setEditing(false);
            setSavedNow(true);
            setReads((n) => n + 1);
          }}
        />
      )}
      <CustomTypes client={client} project={project} />
    </section>
  );
}

interface ParameterValuesProps {
  parameters: readonly ProjectParameter[];
}

function ParameterValues({ parameters }: ParameterValuesProps): JSX.Element {
  return (
    <div className="params-table-frame">
      <table className="params-table">
        <thead>
          <tr>
            <th scope="col">Name</th>
            <th scope="col">Description</th>
            <th scope="col">Shared value</th>
          </tr>
        </thead>
        <tbody>
          {parameters.map((p) => {
            const value = p.value ?? p.default;
            const source = valueSourceText(p);
            return (
              <tr key={p.name}>
                <th scope="row" className="params-name">
                  {p.name}
                </th>
                <td>
                  {p.description !== undefined && (
                    <span className="params-description">{p.description}</span>
                  )}
                  <span className="params-use">{usageText(p)}</span>
                </td>
                <td>
                  {value === undefined ? (
                    <span className="muted">No shared value. Asked for at each execution.</span>
                  ) : (
                    <>
                      <span className="params-value">{value}</span>
                      {source !== undefined && <span className="muted"> {source}</span>}
                    </>
                  )}
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}

interface SharedValuesProps extends ProjectParametersProps {
  parameters: readonly ProjectParameter[];
  onDiscard: () => void;
  onSaved: () => void;
}

function SharedValues({
  client,
  project,
  parameters,
  onDiscard,
  onSaved,
}: SharedValuesProps): JSX.Element {
  const [drafts, setDrafts] = useState(() => draftsOf(parameters));
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<unknown>();
  const changes = valueChanges(parameters, drafts);
  const changed = Object.keys(changes).length > 0;
  const errors = fieldErrorsOf(error, "values.");

  const save = (): void => {
    setSaving(true);
    setError(undefined);
    client.saveProjectValues(project.name, changes).then(onSaved, (e: unknown) => {
      setSaving(false);
      setError(e);
    });
  };

  return (
    <>
      <div className="params-table-frame">
        <table className="params-table params-table-editing">
          <thead>
            <tr>
              <th scope="col">Parameter</th>
              <th scope="col">Shared value</th>
            </tr>
          </thead>
          <tbody>
            {parameters.map((p) => {
              const id = `shared-${p.name}`;
              const reason = errors[p.name]?.at(-1);
              return (
                <tr key={p.name}>
                  <th scope="row">
                    <label htmlFor={id} className="params-name">
                      {p.name}
                    </label>
                    {p.description !== undefined && (
                      <span className="params-description">{p.description}</span>
                    )}
                    <span className="params-use">{usageText(p)}</span>
                  </th>
                  <td>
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
      </div>
      {error !== undefined && Object.keys(errors).length === 0 && <ErrorNotice error={error} />}
      <div className="params-actions">
        <Button disabled={saving || !changed} onClick={save}>
          Save values
        </Button>
        <Button disabled={saving} onClick={onDiscard}>
          Discard changes
        </Button>
      </div>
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
    <section className="params-panel params-types-panel" aria-labelledby="types-title">
      <div className="params-head-text">
        <h2 id="types-title" className="params-title">
          Custom types
        </h2>
        <p className="params-lead">
          Types this project adds to the vocabulary. Only its own scenarios can use them.{" "}
          <Link to={{ page: "vocabulary-types" }}>See them in Vocabulary</Link>
        </p>
      </div>
      <div role="status">
        {resource.status === "loading" && <p className="muted">Loading the custom types…</p>}
        {resource.status === "failed" && <ErrorNotice error={resource.error} alert={false} />}
      </div>
      {resource.status === "ready" && types.length === 0 && (
        <EmptyState icon="book" title="No custom types">
          The project's index defines none. Its scenarios use the vocabulary's types.
        </EmptyState>
      )}
      {types.length > 0 && (
        <ul className="params-types" aria-label="Custom types">
          {types.map((t) => (
            <li key={t.name} className="params-type">
              <code className="params-type-name">{`{${t.name}}`}</code>
              <span className="params-type-description">
                {t.description}
                {t.examples !== undefined && t.examples.length > 0 && (
                  <span className="muted">
                    {t.description === undefined ? "" : " "}
                    Examples: {t.examples.join(", ")}.
                  </span>
                )}
              </span>
              <span className="params-type-values">
                {/* What a value must be: its choices, else its pattern, else its type. */}
                {(t.schema.enum?.map(parameterText) ?? [t.schema.pattern ?? t.schema.type]).map(
                  (v) => (
                    <code key={v} className="params-type-value">
                      {v}
                    </code>
                  ),
                )}
              </span>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
