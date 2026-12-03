import type { JSX } from "react";
import type { ApiClient } from "../api/client";
import type { Info } from "../api/types";
import { useNow } from "../hooks/use-now";
import { useScenario } from "../hooks/use-scenario";
import { stepSummary } from "../lib/scenario";
import { ScenarioBody } from "./scenario-body";
import { ScenarioFrame } from "./scenario-frame";

interface ScenarioPageProps {
  client: ApiClient;
  info: Info;
  executionId: string;
  scenarioId: string;
}

export function ScenarioPage({
  client,
  info,
  executionId,
  scenarioId,
}: ScenarioPageProps): JSX.Element {
  const live = useScenario(client, executionId, scenarioId);
  const now = useNow(live.following);
  return (
    <ScenarioFrame
      live={live}
      executionId={executionId}
      render={(scenario) => (
        <ScenarioBody
          scenario={scenario}
          summary={stepSummary(scenario)}
          engineName={info.engine.name ?? ""}
          executionId={executionId}
          now={now}
        />
      )}
    />
  );
}
