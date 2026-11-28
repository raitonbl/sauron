import type { JSX } from "react";
import type { ApiClient } from "../api/client";
import { useScenario } from "../hooks/use-scenario";
import { useTrace } from "../hooks/use-trace";
import { ScenarioFrame } from "./scenario-frame";
import { TraceView } from "./trace-view";

interface TracesPageProps {
  client: ApiClient;
  executionId: string;
  scenarioId: string;
}

export function TracesPage({ client, executionId, scenarioId }: TracesPageProps): JSX.Element {
  const live = useScenario(client, executionId, scenarioId);
  const trace = useTrace(client, executionId, scenarioId, live.following);
  return (
    <ScenarioFrame
      live={live}
      executionId={executionId}
      page="Traces"
      render={(scenario) => <TraceView scenarioName={scenario.name} trace={trace} />}
    />
  );
}
