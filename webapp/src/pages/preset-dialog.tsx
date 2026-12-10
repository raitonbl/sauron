import { type JSX, useId, useState } from "react";
import { type ApiClient, isApiError } from "../api/client";
import type { Preset, Project, ProjectParameter } from "../api/types";
import { Banner } from "../components/banner";
import { Button } from "../components/button";
import { SidePanel } from "../components/side-panel";
import { plural } from "../lib/format";
import { presetFile, presetNameError } from "../lib/preset";
import { fieldErrorsOf } from "../lib/project";
import { PRESET_TAG } from "../lib/scenario";

interface PresetDialogProps {
  client: ApiClient;
  project: Project;
  // Absent for a new preset.
  preset?: Preset;
  parameters: readonly ProjectParameter[];
  // The names of the project's other presets.
  taken: readonly string[];
  onClose: () => void;
  onSaved: (preset: Preset) => void;
}

// A row of the panel: an index parameter, or one only presets set.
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

// What an empty field of the row means.
function emptyText(row: Row): string {
  if (!row.indexed) {
    return "Not set";
  }
  return row.shared === undefined
    ? "Not set: no shared value"
    : `Not set: shared value ${row.shared}`;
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
  taken,
  onClose,
  onSaved,
}: PresetDialogProps): JSX.Element {
  const id = useId();
  const [rows, setRows] = useState(() => rowsOf(parameters, preset));
  const [name, setName] = useState(preset?.name ?? "");
  const [drafts, setDrafts] = useState<Record<string, string>>(() =>
    Object.fromEntries((preset?.parameters ?? []).map((p) => [p.name, p.value])),
  );
  // The name of a parameter being added; undefined while none is.
  const [added, setAdded] = useState<string>();
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<unknown>();
  const valueErrors = fieldErrorsOf(error, "values.");
  const trimmed = name.trim();
  // The rule is checked while typing; the server's refusal of the name sent shows until it changes.
  const nameError = presetNameError(trimmed, taken) ?? fieldErrorsOf(error).name?.at(-1);
  const file = presetFile(trimmed, preset);

  const add = (): void => {
    const n = (added ?? "").trim();
    if (n !== "" && !rows.some((r) => r.name === n)) {
      setRows((r) => [...r, { name: n, indexed: false }]);
    }
    setAdded(undefined);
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
  // Why the preset cannot be saved yet.
  const locked =
    trimmed === ""
      ? "Give the preset a name."
      : nameError === undefined
        ? undefined
        : "Fix the name to save.";
  const why = isApiError(error)
    ? `: ${(error.body.message ?? error.body.reason).replace(/\.$/, "")}`
    : "";
  return (
    <SidePanel
      open
      title={
        preset === undefined ? (
          "New preset"
        ) : (
          <>
            Edit preset <span className="modal-subject">{preset.name}</span>
          </>
        )
      }
      onClose={onClose}
      actions={
        <>
          <Button onClick={onClose}>Cancel</Button>
          {locked === undefined ? (
            <Button variant="primary" disabled={saving} onClick={save}>
              Save preset
            </Button>
          ) : (
            <Button locked={locked}>Save preset</Button>
          )}
        </>
      }
    >
      <div className="field">
        <label htmlFor={`${id}-name`} className="field-label">
          Name{" "}
          <span className="field-required" aria-hidden="true">
            *
          </span>
        </label>
        <input
          id={`${id}-name`}
          className="input input-mono"
          autoComplete="off"
          required
          value={name}
          aria-invalid={nameError === undefined ? undefined : true}
          aria-describedby={
            nameError === undefined ? `${id}-name-hint` : `${id}-name-error ${id}-name-hint`
          }
          onChange={(e) => {
            setName(e.target.value);
            setError(undefined);
          }}
        />
        {nameError !== undefined && (
          <p id={`${id}-name-error`} className="field-errors" role="alert">
            {nameError}
          </p>
        )}
        <p id={`${id}-name-hint`} className="field-hint">
          {preset === undefined ? (
            <>
              The name becomes the file <span className="params-mono">{file}</span> and the tag{" "}
              <span className="params-mono">
                {PRESET_TAG}
                {trimmed === "" ? "<name>" : trimmed}
              </span>
              . It cannot be one the project already has.
            </>
          ) : (
            <>
              Saved as <span className="params-mono">{file}</span>. Scenarios pick it with{" "}
              <span className="params-mono">
                {PRESET_TAG}
                {trimmed === "" ? "<name>" : trimmed}
              </span>
              .
              {preset.numberOfScenarios > 0 &&
                ` Renaming it leaves the ${plural(preset.numberOfScenarios, "scenario", "scenarios")} that use the old tag without a preset.`}
            </>
          )}
        </p>
      </div>
      <fieldset className="preset-form">
        <legend className="field-label">Parameters</legend>
        {rows.length === 0 && <p className="muted">The project's index declares no parameter.</p>}
        {rows.map((r) => {
          const fieldId = `${id}-value-${r.name}`;
          const reason = valueErrors[r.name]?.at(-1);
          return (
            <div key={r.name} className="preset-form-row">
              <label htmlFor={fieldId} className="preset-form-name">
                {r.name}
              </label>
              <span id={`${fieldId}-description`} className="preset-form-description">
                {r.indexed ? r.description : "Preset only, not in the index"}{" "}
                <span className="visually-hidden">
                  {r.shared === undefined
                    ? "Empty: no shared value."
                    : `Empty: the shared value ${r.shared}.`}
                </span>
              </span>
              <div className="preset-form-value">
                <input
                  id={fieldId}
                  className="input input-mono"
                  autoComplete="off"
                  placeholder={emptyText(r)}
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
                  <span id={`${fieldId}-resolved`} className="field-hint">
                    Resolves to <span className="params-mono">{r.resolved}</span>
                  </span>
                )}
                {reason !== undefined && (
                  <p id={`${fieldId}-error`} className="field-errors" role="alert">
                    {reason}
                  </p>
                )}
              </div>
            </div>
          );
        })}
        <div className="preset-form-add">
          {added === undefined ? (
            <Button icon="plus" onClick={() => setAdded("")}>
              Add a parameter
            </Button>
          ) : (
            <>
              <div className="field field-grow">
                <label htmlFor={`${id}-add`} className="field-label">
                  Parameter to add
                </label>
                <input
                  id={`${id}-add`}
                  className="input input-mono"
                  autoComplete="off"
                  // biome-ignore lint/a11y/noAutofocus: the field appears because its button was pressed.
                  autoFocus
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
              </div>
              <Button icon="plus" disabled={added.trim() === ""} onClick={add}>
                Add
              </Button>
            </>
          )}
        </div>
      </fieldset>
      {error !== undefined && !handled && (
        <Banner kind="failed">
          Could not save <span className="params-mono">{file}</span>
          {why}. Your changes are still here. Fix what stops the save, then save again.
        </Banner>
      )}
    </SidePanel>
  );
}
