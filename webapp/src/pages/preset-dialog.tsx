import { type JSX, useId, useState } from "react";
import type { ApiClient } from "../api/client";
import type { Preset, Project, ProjectParameter } from "../api/types";
import { ErrorNotice } from "../components/error-notice";
import { Icon } from "../components/icon";
import { Modal } from "../components/modal";
import { plural } from "../lib/format";
import { fieldErrorsOf } from "../lib/project";
import { PRESET_TAG } from "../lib/scenario";

interface PresetDialogProps {
  client: ApiClient;
  project: Project;
  // Absent for a new preset.
  preset?: Preset;
  parameters: readonly ProjectParameter[];
  onClose: () => void;
  onSaved: () => void;
}

// A row of the dialog: an index parameter, or one only presets set.
interface Row {
  name: string;
  description?: string;
  shared?: string;
  indexed: boolean;
  resolved?: string;
}

function rowsOf(parameters: readonly ProjectParameter[], preset?: Preset): Row[] {
  const rows: Row[] = parameters.map((p) => ({
    name: p.name,
    ...(p.description === undefined ? {} : { description: p.description }),
    ...(p.value === undefined ? {} : { shared: p.value }),
    indexed: true,
  }));
  for (const p of preset?.parameters ?? []) {
    const row = rows.find((r) => r.name === p.name);
    const resolved = p.resolvedValue === p.value ? {} : { resolved: p.resolvedValue };
    if (row === undefined) {
      rows.push({ name: p.name, indexed: false, ...resolved });
    } else {
      Object.assign(row, resolved);
    }
  }
  return rows;
}

// The values a save sends: every filled field, trimmed.
export function presetValues(drafts: Readonly<Record<string, string>>): Record<string, string> {
  return Object.fromEntries(
    Object.entries(drafts)
      .map(([k, v]): [string, string] => [k.trim(), v.trim()])
      .filter(([k, v]) => k !== "" && v !== ""),
  );
}

export function PresetDialog({
  client,
  project,
  preset,
  parameters,
  onClose,
  onSaved,
}: PresetDialogProps): JSX.Element {
  const id = useId();
  const [rows, setRows] = useState(() => rowsOf(parameters, preset));
  const [name, setName] = useState(preset?.name ?? "");
  const [drafts, setDrafts] = useState<Record<string, string>>(() =>
    Object.fromEntries((preset?.parameters ?? []).map((p) => [p.name, p.value])),
  );
  const [added, setAdded] = useState("");
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<unknown>();
  const valueErrors = fieldErrorsOf(error, "values.");
  const nameError = fieldErrorsOf(error).name?.at(-1);
  const trimmed = name.trim();
  const file = `${trimmed === "" ? "<name>" : trimmed}.preset.yaml`;

  const add = (): void => {
    const n = added.trim();
    if (n !== "" && !rows.some((r) => r.name === n)) {
      setRows((r) => [...r, { name: n, indexed: false }]);
    }
    setAdded("");
  };

  const save = (): void => {
    setSaving(true);
    setError(undefined);
    const values = presetValues(drafts);
    const write =
      preset === undefined
        ? client.createPreset(project.name, { name: trimmed, values })
        : client.updatePreset(project.name, preset.name, {
            ...(trimmed === preset.name ? {} : { name: trimmed }),
            values,
          });
    write.then(onSaved, (e: unknown) => {
      setSaving(false);
      setError(e);
    });
  };

  const handled = nameError !== undefined || Object.keys(valueErrors).length > 0;
  return (
    <Modal
      open
      className="preset-dialog"
      title={
        preset === undefined ? (
          "New preset"
        ) : (
          <>
            Edit preset <span className="wizard-mono">{preset.name}</span>
          </>
        )
      }
      onClose={onClose}
    >
      <div className="field">
        <label htmlFor={`${id}-name`} className="field-label">
          Name <span aria-hidden="true">*</span>
        </label>
        <input
          id={`${id}-name`}
          className="input input-mono"
          autoComplete="off"
          required
          value={name}
          aria-invalid={nameError === undefined ? undefined : true}
          aria-describedby={`${id}-name-hint`}
          onChange={(e) => setName(e.target.value)}
        />
        <p id={`${id}-name-hint`} className="field-hint">
          Saved as <code>{file}</code>. Scenarios pick it with{" "}
          <code>
            {PRESET_TAG}
            {trimmed === "" ? "<name>" : trimmed}
          </code>
          .
          {preset !== undefined &&
            preset.numberOfScenarios > 0 &&
            ` Renaming it leaves the ${plural(preset.numberOfScenarios, "scenario", "scenarios")} that use the old tag without a preset.`}
        </p>
        {nameError !== undefined && (
          <p className="field-errors" role="alert">
            {nameError}
          </p>
        )}
      </div>
      <fieldset className="preset-parameters">
        <legend className="field-label">Parameters</legend>
        {rows.length === 0 && <p className="muted">The project's index declares no parameter.</p>}
        {rows.map((r) => {
          const fieldId = `${id}-value-${r.name}`;
          const reason = valueErrors[r.name]?.at(-1);
          return (
            <div key={r.name} className="preset-parameter">
              <label htmlFor={fieldId} className="wizard-mono preset-parameter-name">
                {r.name}
              </label>
              <span id={`${fieldId}-description`} className="muted preset-parameter-description">
                {r.indexed ? r.description : "Preset only, not in the index"}{" "}
                <span className="visually-hidden">
                  {r.shared === undefined
                    ? "Empty: no shared value."
                    : `Empty: the shared value ${r.shared}.`}
                </span>
              </span>
              <input
                id={fieldId}
                className="input input-mono"
                autoComplete="off"
                placeholder={
                  r.shared === undefined
                    ? "Not set: no shared value"
                    : `Not set: shared value ${r.shared}`
                }
                value={drafts[r.name] ?? ""}
                aria-invalid={reason === undefined ? undefined : true}
                aria-describedby={[
                  `${fieldId}-description`,
                  r.resolved === undefined ? "" : `${fieldId}-resolved`,
                  reason === undefined ? "" : `${fieldId}-error`,
                ]
                  .filter((s) => s !== "")
                  .join(" ")}
                onChange={(e) => setDrafts((d) => ({ ...d, [r.name]: e.target.value }))}
              />
              {r.resolved !== undefined && (
                <span id={`${fieldId}-resolved`} className="muted preset-parameter-resolved">
                  Resolves to <code>{r.resolved}</code>
                </span>
              )}
              {reason !== undefined && (
                <p id={`${fieldId}-error`} className="field-errors" role="alert">
                  {reason}
                </p>
              )}
            </div>
          );
        })}
        <label htmlFor={`${id}-add`} className="field-label">
          Parameter to add
        </label>
        <div className="preset-add">
          <input
            id={`${id}-add`}
            className="input input-mono"
            autoComplete="off"
            placeholder="parameterName"
            value={added}
            onChange={(e) => setAdded(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter") {
                e.preventDefault();
                add();
              }
            }}
          />
          <button type="button" className="button" disabled={added.trim() === ""} onClick={add}>
            <Icon name="plus" />
            Add a parameter
          </button>
        </div>
      </fieldset>
      {error !== undefined && !handled && <ErrorNotice error={error} />}
      <div className="leave-actions">
        <button type="button" className="button" onClick={onClose}>
          Cancel
        </button>
        <button
          type="button"
          className="button button-primary"
          disabled={saving || trimmed === ""}
          onClick={save}
        >
          Save preset
        </button>
      </div>
    </Modal>
  );
}
