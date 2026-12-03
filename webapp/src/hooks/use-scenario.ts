import type { ApiClient } from "../api/client";
import { type Live, stateOf } from "../api/stream";
import type { Scenario } from "../api/types";
import type { ExecutionView } from "../state/execution";
import { useExecution } from "./use-execution";

export interface ScenarioLive {
  live: Live<ExecutionView>;
  view?: ExecutionView;
  scenario?: Scenario;
  // The scenario is pending or running and the stream is live: logs and traces keep reading.
  following: boolean;
}

// The scenario, logs and traces pages: one execution stream opened with the scenario.
export function useScenario(
  client: ApiClient,
  executionId: string,
  scenarioId: string,
): ScenarioLive {
  const live = useExecution(client, executionId, scenarioId);
  const view = stateOf(live);
  const scenario = view?.scenario;
  const following =
    live.status === "live" &&
    scenario !== undefined &&
    (scenario.state === "PENDING" || scenario.state === "RUNNING");
  return {
    live,
    following,
    ...(view === undefined ? {} : { view }),
    ...(scenario === undefined ? {} : { scenario }),
  };
}
