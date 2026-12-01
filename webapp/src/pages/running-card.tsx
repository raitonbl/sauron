import { type JSX, useId } from "react";
import type { ScenarioSummary } from "../api/types";
import { Link } from "../components/link";
import { StepBar } from "../components/step-bar";
import { clock, elapsed } from "../lib/format";
import { stepPosition } from "../lib/scenario";

interface RunningCardProps {
  executionId: string;
  scenario: ScenarioSummary;
  featureName: string;
  now: number;
}

export function RunningCard({
  executionId,
  scenario,
  featureName,
  now,
}: RunningCardProps): JSX.Element {
  const titleId = useId();
  const time = clock(elapsed(scenario.startDate, scenario.completionDate, now) ?? 0, "ms");
  return (
    <article aria-labelledby={titleId} className="running-card">
      <p className="running-card-head">
        <span>{featureName}</span>
        <span className="running-clock">{time}</span>
      </p>
      <h3 id={titleId} className="running-card-title">
        <Link to={{ page: "scenario", executionId, scenarioId: scenario.id }} className="card-link">
          {scenario.name}
        </Link>
      </h3>
      <StepBar position={stepPosition(scenario)} stepCount={scenario.stepCount} />
      {scenario.currentStep !== undefined && (
        <p className="running-card-now">{`Now: ${scenario.currentStep.text}`}</p>
      )}
    </article>
  );
}
