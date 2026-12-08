import { type JSX, useId, useState } from "react";
import type { Preset } from "../api/types";
import { ErrorNotice } from "../components/error-notice";
import { plural } from "../lib/format";
import { PRESET_TAG } from "../lib/scenario";
import { selectedCount } from "../state/files";
import type { WizardState } from "../state/wizard";
import { PresetView } from "./preset-view";

interface NewExecutionPresetsProps {
  state: WizardState;
}

// The selected scenarios by the preset they run with; nothing when the project has no preset.
export function NewExecutionPresets({ state }: NewExecutionPresetsProps): JSX.Element | null {
  const id = useId();
  const [shown, setShown] = useState<Preset>();
  const { presets, presetsError } = state;
  if (presets === undefined) {
    return (
      <section className="wizard-section" aria-labelledby={`${id}-presets`}>
        <h2 id={`${id}-presets`} className="wizard-section-title">
          Presets
        </h2>
        <div role="status">
          {presetsError === undefined ? (
            <p className="muted">Loading the presets…</p>
          ) : (
            <ErrorNotice error={presetsError} alert={false} />
          )}
        </div>
      </section>
    );
  }
  if (presets.length === 0) {
    return null;
  }
  const used = presets.filter((p) => p.numberOfScenarios > 0);
  const selected =
    state.validation === undefined ? 0 : selectedCount(state.selection, state.validation).scenarios;
  const none = Math.max(0, selected - used.reduce((n, p) => n + p.numberOfScenarios, 0));
  return (
    <section className="wizard-section" aria-labelledby={`${id}-presets`}>
      <h2 id={`${id}-presets`} className="wizard-section-title">
        Presets
      </h2>
      <p className="field-hint">
        The {plural(selected, "selected scenario", "selected scenarios")}, grouped by preset. A
        scenario uses the preset its <code>{PRESET_TAG}&lt;name&gt;</code> tag names; a tag on a
        scenario beats one on its feature.
      </p>
      <ul className="preset-groups">
        {used.map((p) => (
          <li key={p.name} className="preset-group">
            <button
              type="button"
              className="button wizard-mono"
              aria-label={`See what the preset ${p.name} sets`}
              onClick={() => setShown(p)}
            >
              {p.name}
            </button>
            <span>{plural(p.numberOfScenarios, "scenario", "scenarios")}</span>
            <span className="muted wizard-mono">{p.file}</span>
          </li>
        ))}
        {none > 0 && (
          <li className="preset-group">
            <span>No preset</span>
            <span>{plural(none, "scenario", "scenarios")}</span>
            <span className="muted">Use the project's values.</span>
          </li>
        )}
      </ul>
      {shown !== undefined && (
        <PresetView
          preset={shown}
          selected={selected}
          names={(state.scanned ?? []).map((p) => p.name)}
          onClose={() => setShown(undefined)}
        />
      )}
    </section>
  );
}
