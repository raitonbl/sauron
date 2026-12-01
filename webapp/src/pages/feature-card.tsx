import { type JSX, useId } from "react";
import type { Feature, ScenarioSummary } from "../api/types";
import { Link } from "../components/link";
import { StateBadge } from "../components/state-badge";
import { featureName, totalOf } from "../lib/execution";
import { clock, countsLabel, elapsed, plural } from "../lib/format";
import { ScenarioSquares } from "./scenario-squares";

interface FeatureCardProps {
  executionId: string;
  feature: Feature;
  scenarios: readonly ScenarioSummary[];
  now: number;
}

export function FeatureCard({
  executionId,
  feature,
  scenarios,
  now,
}: FeatureCardProps): JSX.Element {
  const titleId = useId();
  const took = elapsed(feature.startDate, feature.completionDate, now);
  return (
    <article aria-labelledby={titleId} className="feature-card">
      <div className="execution-card-head">
        <h3 id={titleId} className="feature-card-title">
          <Link to={{ page: "feature", executionId, featureId: feature.id }} className="card-link">
            {featureName(feature)}
          </Link>
        </h3>
        <StateBadge state={feature.state} />
      </div>
      {feature.description !== undefined && (
        <p className="feature-card-description">{feature.description}</p>
      )}
      <ScenarioSquares
        executionId={executionId}
        scenarios={scenarios}
        label={`Scenarios: ${countsLabel(feature.scenarioCount)}`}
      />
      <p className="feature-card-foot">
        <span>{plural(totalOf(feature.scenarioCount), "scenario", "scenarios")}</span>
        <span className="feature-card-clock">{took === undefined ? "" : clock(took, "ms")}</span>
      </p>
    </article>
  );
}
