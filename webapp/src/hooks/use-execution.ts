import type { ApiClient } from "../api/client";
import { type Live, smallestEventId } from "../api/stream";
import { applyExecutionEvent, type ExecutionView } from "../state/execution";
import { useLive } from "./use-live";

// The one stream of every /execution/<id>/… page. Opening another scenario restarts the watch,
// so the scenario's GET follows the same open → GET → skip rule as the rest.
export function useExecution(
  client: ApiClient,
  executionId: string,
  scenarioId?: string,
): Live<ExecutionView> {
  return useLive<ExecutionView>(`${executionId}/${scenarioId ?? ""}`, {
    url: `/api/v1/event?executionId=${encodeURIComponent(executionId)}`,
    load: async () => {
      const [execution, features, scenarios, scenario] = await Promise.all([
        client.getExecution(executionId),
        client.listFeatures(executionId),
        client.listScenarios(executionId),
        scenarioId === undefined ? undefined : client.getScenario(executionId, scenarioId),
      ]);
      const state: ExecutionView = {
        execution: execution.value,
        features: features.items,
        scenarios: scenarios.items,
        removed: false,
        ...(scenario === undefined ? {} : { scenario: scenario.value }),
      };
      return {
        state,
        eventId: smallestEventId(
          execution.eventId,
          features.eventId,
          scenarios.eventId,
          scenario?.eventId,
        ),
      };
    },
    apply: applyExecutionEvent,
  });
}
