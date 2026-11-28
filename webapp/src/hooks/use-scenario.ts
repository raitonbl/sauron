import type { ApiClient } from "../api/client";
import type { Live } from "../api/stream";
import type { Scenario } from "../api/types";
import type { ExecutionView } from "../state/execution";
import { useExecution } from "./use-execution";
import { useNow } from "./use-now";

export interface ScenarioLive {
  live: Live<ExecutionView>;
  view?: ExecutionView;
  scenario?: Scenario;
  // The scenario is waiting or running and the stream is live: logs and traces keep reading.
  following: boolean;
  now: number;
}

// The scenario, logs and traces pages: one execution stream opened with the scenario.
export function useScenario(
  client: ApiClient,
  executionId: string,
  scenarioId: string,
): ScenarioLive {
  const live = useExecution(client, executionId, scenarioId);
  const view = "state" in live ? live.state : undefined;
  const scenario = view?.scenario;
  const following =
    live.status === "live" &&
    scenario !== undefined &&
    (scenario.state === "WAITING" || scenario.state === "RUNNING");
  const now = useNow(following);
  return {
    live,
    following,
    now,
    ...(view === undefined ? {} : { view }),
    ...(scenario === undefined ? {} : { scenario }),
  };
}
