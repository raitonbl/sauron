import { type JSX, useState } from "react";
import type { ApiClient } from "../api/client";
import { useLogTail } from "../hooks/use-log-tail";
import { useScenario } from "../hooks/use-scenario";
import { filterLog, type LogLevel, levelChips } from "../state/log";
import { LogView } from "./log-view";
import { ScenarioFrame } from "./scenario-frame";

interface LogsPageProps {
  client: ApiClient;
  executionId: string;
  scenarioId: string;
}

export function LogsPage({ client, executionId, scenarioId }: LogsPageProps): JSX.Element {
  const live = useScenario(client, executionId, scenarioId);
  const tail = useLogTail(client, executionId, scenarioId, live.following);
  const [level, setLevel] = useState<LogLevel | undefined>(undefined);
  const [query, setQuery] = useState("");
  return (
    <ScenarioFrame
      live={live}
      executionId={executionId}
      page="Logs"
      render={(scenario) => (
        <LogView
          scenarioName={scenario.name}
          chips={levelChips(tail.lines)}
          level={level}
          onLevel={setLevel}
          query={query}
          onQuery={setQuery}
          following={live.following}
          held={tail.lines.length}
          lines={filterLog(tail.lines, level, query)}
        />
      )}
    />
  );
}
