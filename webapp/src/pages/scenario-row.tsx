import type { JSX } from "react";
import type { ScenarioSummary } from "../api/types";
import { Icon } from "../components/icon";
import { Link } from "../components/link";
import { StateBadge } from "../components/state-badge";
import { elapsedClock } from "../lib/format";
import { PRESET_TAG, visibleTags } from "../lib/scenario";
import { ScenarioProgress } from "./scenario-progress";

interface ScenarioRowProps {
  executionId: string;
  scenario: ScenarioSummary;
  // The preset the feature's own tag names; a scenario whose own tag names another overrides it.
  featurePreset?: string;
  now: number;
}

export function ScenarioRow({
  executionId,
  scenario,
  featurePreset,
  now,
}: ScenarioRowProps): JSX.Element {
  // The feature's preset tag is in the feature's header; a scenario's own stays among its tags.
  const { shown, more } = visibleTags(
    scenario.tag?.filter((t) => t !== `${PRESET_TAG}${featurePreset}`),
  );
  const overrides = featurePreset !== undefined && scenario.preset !== featurePreset;
  const took = elapsedClock(scenario.startDate, scenario.completionDate, now);
  return (
    <li className={`scenario-row scenario-row-${scenario.state.toLowerCase()}`}>
      <div className="scenario-row-main">
        <Link
          to={{ page: "scenario", executionId, scenarioId: scenario.id }}
          className="scenario-row-name card-link"
        >
          {scenario.name}
        </Link>
        {(scenario.preset !== undefined || shown.length > 0) && (
          <span className="tags">
            {scenario.preset !== undefined && (
              <span className={overrides ? "preset-chip preset-chip-own" : "preset-chip"}>
                <Icon name="sliders" size={14} />
                preset: {scenario.preset}
              </span>
            )}
            {scenario.preset !== undefined && overrides && (
              <span className="scenario-row-overrides">overrides {featurePreset}</span>
            )}
            {shown.map((tag) => (
              <span key={tag} className="pill">
                {tag}
              </span>
            ))}
            {more > 0 && <span className="pill">{`+${more} more`}</span>}
          </span>
        )}
      </div>
      <div className="scenario-row-facts">
        <ScenarioProgress scenario={scenario} />
        <span className="scenario-row-clock">{took}</span>
        <StateBadge state={scenario.state} />
      </div>
    </li>
  );
}
