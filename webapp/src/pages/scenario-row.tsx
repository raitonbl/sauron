import type { JSX } from "react";
import type { ScenarioSummary } from "../api/types";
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
  // A preset tag is shown beside its chip, or, as the feature's, in the feature's header.
  const { shown, more } = visibleTags(scenario.tag?.filter((t) => !t.startsWith(PRESET_TAG)));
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
        {scenario.preset !== undefined && scenario.preset !== featurePreset && (
          <span className="scenario-row-preset">
            <span className="preset-chip">preset: {scenario.preset}</span>
            {featurePreset !== undefined && (
              <span className="muted">overrides {featurePreset}</span>
            )}
            <span className="pill">
              {PRESET_TAG}
              {scenario.preset}
            </span>
          </span>
        )}
        {shown.length > 0 && (
          <span className="tags">
            {shown.map((tag) => (
              <span key={tag} className="pill">
                {tag}
              </span>
            ))}
            {more > 0 && <span className="pill">{`+${more}`}</span>}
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
