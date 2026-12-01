import type { JSX } from "react";
import type { ScenarioSummary } from "../api/types";
import { StepBar } from "../components/step-bar";
import { stepPosition } from "../lib/scenario";

interface ScenarioProgressProps {
  scenario: ScenarioSummary;
}

export function ScenarioProgress({ scenario }: ScenarioProgressProps): JSX.Element {
  // All steps empty; hidden because "Step 0 of N" says nothing the PENDING badge does not.
  if (scenario.state === "PENDING") {
    return (
      <span aria-hidden="true">
        <StepBar position={0} stepCount={scenario.stepCount} />
      </span>
    );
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
