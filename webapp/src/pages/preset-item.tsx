import { type JSX, useState } from "react";
import type { Preset } from "../api/types";
import { Button } from "../components/button";
import { IconButton } from "../components/icon-button";
import { plural } from "../lib/format";

// How many names a preset's row shows before "+N more".
const SHOWN_NAMES = 2;

interface PresetItemProps {
  preset: Preset;
  onEdit: () => void;
  onRemove: () => void;
}

export function PresetItem({ preset, onEdit, onRemove }: PresetItemProps): JSX.Element {
  const [all, setAll] = useState(false);
  const names = preset.parameters.map((p) => p.name);
  const more = names.length - SHOWN_NAMES;
  return (
    <li className="presets-item">
      <div className="presets-item-part">
        <h3 className="preset-chip">{preset.name}</h3>
        <span className="presets-item-quiet">{preset.file}</span>
      </div>
      <div className="presets-item-part">
        <span>Sets {plural(names.length, "parameter", "parameters")}</span>
        <span className="presets-item-names">
          {(all ? names : names.slice(0, SHOWN_NAMES)).map((n) => (
            <span key={n} className="tag">
              {n}
            </span>
          ))}
          {more > 0 && !all && (
            <button type="button" className="tag-more" onClick={() => setAll(true)}>
              +{more} more
              <span className="visually-hidden">
                {" "}
                parameters: {names.slice(SHOWN_NAMES).join(", ")}
              </span>
            </button>
          )}
        </span>
      </div>
      <div className="presets-item-part">
        <span>Used by {plural(preset.numberOfScenarios, "scenario", "scenarios")}</span>
        <span className="presets-item-quiet">{preset.tag}</span>
      </div>
      <div className="presets-item-actions">
        <Button onClick={onEdit}>
          Edit<span className="visually-hidden"> the preset {preset.name}</span>
        </Button>
        <IconButton icon="trash" label={`Remove the preset ${preset.name}`} onClick={onRemove} />
      </div>
    </li>
  );
}
