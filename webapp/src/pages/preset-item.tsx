import type { JSX } from "react";
import type { Preset } from "../api/types";
import { Icon } from "../components/icon";
import { plural } from "../lib/format";

// How many names a preset's card shows before "+N more".
const SHOWN_NAMES = 2;

interface PresetItemProps {
  preset: Preset;
  onEdit: () => void;
  onRemove: () => void;
}

export function PresetItem({ preset, onEdit, onRemove }: PresetItemProps): JSX.Element {
  const names = preset.parameters.map((p) => p.name);
  const more = names.length - SHOWN_NAMES;
  return (
    <li className="preset-item">
      <div className="preset-item-head">
        <span className="preset-name wizard-mono">{preset.name}</span>
        <span className="muted wizard-mono preset-file">{preset.file}</span>
      </div>
      <div className="preset-item-sets">
        <span>Sets {plural(names.length, "parameter", "parameters")}</span>
        {names.slice(0, SHOWN_NAMES).map((n) => (
          <span key={n} className="tag">
            {n}
          </span>
        ))}
        {more > 0 && <span className="muted">+{more} more</span>}
      </div>
      <div className="preset-item-used">
        <span>Used by {plural(preset.numberOfScenarios, "scenario", "scenarios")}</span>
        <code className="muted">{preset.tag}</code>
      </div>
      <div className="preset-item-actions">
        <button type="button" className="button" onClick={onEdit}>
          Edit<span className="visually-hidden"> the preset {preset.name}</span>
        </button>
        <button
          type="button"
          className="button"
          aria-label={`Remove the preset ${preset.name}`}
          onClick={onRemove}
        >
          <Icon name="trash" />
        </button>
      </div>
    </li>
  );
}
