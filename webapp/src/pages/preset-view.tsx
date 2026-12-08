import type { JSX } from "react";
import type { Preset } from "../api/types";
import { Modal } from "../components/modal";
import { plural } from "../lib/format";

interface PresetViewProps {
  preset: Preset;
  selected: number;
  // The parameters the selected scenarios use.
  names: readonly string[];
  onClose: () => void;
}

export function PresetView({ preset, selected, names, onClose }: PresetViewProps): JSX.Element {
  const unset = names.filter((n) => !preset.parameters.some((p) => p.name === n));
  return (
    <Modal
      open
      title={
        <>
          Preset <span className="wizard-mono">{preset.name}</span>
        </>
      }
      onClose={onClose}
    >
      <p className="muted">
        <span className="wizard-mono">{preset.file}</span>. {preset.numberOfScenarios} of the{" "}
        {plural(selected, "selected scenario", "selected scenarios")}.
      </p>
      <dl className="preset-values" aria-label="Parameters">
        {preset.parameters.map((p) => (
          <div key={p.name} className="preset-value">
            <dt className="wizard-mono">{p.name}</dt>
            <dd className="wizard-mono">{p.resolvedValue}</dd>
          </div>
        ))}
        {unset.map((n) => (
          <div key={n} className="preset-value">
            <dt className="wizard-mono">{n}</dt>
            <dd className="muted">Not set by this preset</dd>
          </div>
        ))}
      </dl>
      <p className="field-hint">
        Read only. Scenarios take this preset from the tag <code>{preset.tag}</code>. A value typed
        on this page overrides it for this execution.
      </p>
      <div className="leave-actions">
        <button type="button" className="button" onClick={onClose}>
          Close
        </button>
      </div>
    </Modal>
  );
}
