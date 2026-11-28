import type { JSX } from "react";
import type { ApiClient } from "../api/client";
import type { Info, Scenario } from "../api/types";
import { useScenario } from "../hooks/use-scenario";
import { stepPosition } from "../lib/scenario";
import { ScenarioBody } from "./scenario-body";
import { ScenarioFrame } from "./scenario-frame";

interface ScenarioPageProps {
  client: ApiClient;
  info: Info;
  executionId: string;
  scenarioId: string;
}

function skippedText(skipped: number): string {
  if (skipped === 0) {
    return "";
  }
  return skipped === 1 ? " The last step was skipped." : ` The last ${skipped} steps were skipped.`;
}

export function stepSummary(scenario: Scenario): string {
  const n = scenario.stepCount;
  switch (scenario.state) {
    case "RUNNING":
      return `Step ${stepPosition(scenario)} of ${n} is running. This page updates as each step finishes.`;
    case "PASSED":
      return n === 1 ? "The step passed." : `All ${n} steps passed.`;
    case "WAITING":
      return "Waiting for its turn.";
    case "CANCELLED":
      return "Cancelled.";
    case "SKIPPED":
      return "Skipped.";
    case "FAILED":
    case "ERRORED": {
      const steps = scenario.step ?? [];
      const failing = steps.find((s) => s.state === "FAILED" || s.state === "ERRORED");
      if (failing === undefined) {
        return scenario.state === "FAILED"
          ? "Failed outside its steps."
          : "Errored outside its steps.";
      }
      const skipped = steps.filter((s) => s.index > failing.index && s.state === "SKIPPED").length;
      return `Step ${failing.index + 1} of ${n} failed.${skippedText(skipped)}`;
    }
  }
}

export function ScenarioPage({
  client,
  info,
  executionId,
  scenarioId,
}: ScenarioPageProps): JSX.Element {
  const live = useScenario(client, executionId, scenarioId);
  return (
    <ScenarioFrame
      live={live}
      executionId={executionId}
      render={(scenario) => (
        <ScenarioBody
          scenario={scenario}
          summary={stepSummary(scenario)}
          engineName={info.engine.name}
          executionId={executionId}
          now={live.now}
        />
      )}
    />
  );
}
