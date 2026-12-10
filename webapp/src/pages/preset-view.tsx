import type { JSX } from "react";
import type { Preset } from "../api/types";
import { Button } from "../components/button";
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
      size="wide"
      title={
        <>
          Preset <span className="params-mono">{preset.name}</span>
        </>
      }
      onClose={onClose}
      actions={<Button onClick={onClose}>Close</Button>}
    >
      <p className="preset-view-facts">
        <span className="params-mono">{preset.file}</span>
        <span>
          {preset.numberOfScenarios} of the{" "}
          {plural(selected, "selected scenario", "selected scenarios")}
        </span>
      </p>
      <div className="preset-view-parameters">
        <h3 className="field-label">Parameters</h3>
        <dl className="preset-view-values" aria-label="Parameters">
          {preset.parameters.map((p) => (
            <div key={p.name} className="preset-view-value">
              <dt>{p.name}</dt>
              <dd className="params-mono">{p.resolvedValue}</dd>
            </div>
          ))}
          {unset.map((n) => (
            <div key={n} className="preset-view-value">
              <dt>{n}</dt>
              <dd className="muted">Not set by this preset</dd>
            </div>
          ))}
        </dl>
      </div>
      <p className="field-hint">
        Read only. Scenarios take this preset from the tag{" "}
        <span className="params-mono">{preset.tag}</span>. A value typed on this page overrides it
        for this execution.
      </p>
    </Modal>
  );
}
