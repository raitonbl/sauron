import type { JSX } from "react";
import type { ScenarioSummary } from "../api/types";
import { Link } from "../components/link";
import { StateBadge } from "../components/state-badge";
import { clock, elapsed } from "../lib/format";
import { visibleTags } from "../lib/scenario";
import { ScenarioProgress } from "./scenario-progress";

interface ScenarioRowProps {
  executionId: string;
  scenario: ScenarioSummary;
  now: number;
}

export function ScenarioRow({ executionId, scenario, now }: ScenarioRowProps): JSX.Element {
  const { shown, more } = visibleTags(scenario.tag);
  const took = elapsed(scenario.startDate, scenario.completionDate, now);
  return (
    <li className={`scenario-row scenario-row-${scenario.state.toLowerCase()}`}>
      <div className="scenario-row-main">
        <Link
          to={{ page: "scenario", executionId, scenarioId: scenario.id }}
          className="scenario-row-name card-link"
        >
          {scenario.name}
        </Link>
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
        <span className="scenario-row-clock">{took === undefined ? "" : clock(took, "ms")}</span>
        <StateBadge state={scenario.state} />
      </div>
    </li>
  );
}
