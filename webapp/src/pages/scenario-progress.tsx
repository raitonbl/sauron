import type { JSX } from "react";
import type { ScenarioSummary } from "../api/types";
import { StepBar } from "../components/step-bar";
import { stepPosition } from "../lib/scenario";

interface ScenarioProgressProps {
  scenario: ScenarioSummary;
}

export function ScenarioProgress({ scenario }: ScenarioProgressProps): JSX.Element | null {
  if (scenario.state === "WAITING") {
    return null;
  }
  if (scenario.state === "RUNNING") {
    return <StepBar position={stepPosition(scenario)} stepCount={scenario.stepCount} />;
  }
  return (
    <span className="scenario-row-steps">
      {`${scenario.finishedStepCount} of ${scenario.stepCount} steps`}
    </span>
  );
}
