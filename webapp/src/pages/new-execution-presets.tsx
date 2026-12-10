import { type JSX, useId, useState } from "react";
import type { Preset } from "../api/types";
import { ErrorNotice } from "../components/error-notice";
import { IconButton } from "../components/icon-button";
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
      <section className="params-card" aria-labelledby={`${id}-presets`}>
        <h2 id={`${id}-presets`} className="params-title">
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
  // The server's count is the one the presets' counts add up to; the page's own is the fallback.
  const selected =
    state.presetScenarioCount ??
    (state.validation === undefined
      ? 0
      : selectedCount(state.selection, state.validation).scenarios);
  const none = Math.max(0, selected - used.reduce((n, p) => n + p.numberOfScenarios, 0));
  return (
    <section className="params-card" aria-labelledby={`${id}-presets`}>
      <h2 id={`${id}-presets`} className="params-title">
        Presets
      </h2>
      <p className="params-card-lead">
        The {plural(selected, "selected scenario", "selected scenarios")}, grouped by preset. A
        scenario uses the preset its <span className="params-mono">{PRESET_TAG}&lt;name&gt;</span>{" "}
        tag names; a tag on a scenario beats one on its feature.
      </p>
      <ul className="preset-cards">
        {used.map((p) => (
          <li key={p.name} className="preset-card">
            <span className="preset-card-text">
              <span className="preset-card-head">
                <span className="preset-chip">{p.name}</span>
                <span className="preset-card-count">
                  {plural(p.numberOfScenarios, "scenario", "scenarios")}
                </span>
              </span>
              <span className="preset-card-file">{p.file}</span>
            </span>
            <IconButton
              icon="search"
              label={`See what the preset ${p.name} sets`}
              onClick={() => setShown(p)}
            />
          </li>
        ))}
        {none > 0 && (
          <li className="preset-card preset-card-none">
            <span className="preset-card-text">
              <span className="preset-card-head">
                <span className="params-source-project">No preset</span>
                <span className="preset-card-count">{plural(none, "scenario", "scenarios")}</span>
              </span>
              <span className="field-hint">Use the project's values.</span>
            </span>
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
