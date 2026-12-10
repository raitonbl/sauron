import { type JSX, useState } from "react";
import type { ApiClient } from "../api/client";
import { stateOf } from "../api/stream";
import { ConnectionBanner } from "../components/connection-banner";
import { useExecution } from "../hooks/use-execution";
import { useNow } from "../hooks/use-now";
import { useRoute } from "../hooks/use-route";
import { executionActions } from "../lib/execution";
import { isFinished } from "../state/execution";
import { ExecutionOverview } from "./execution-overview";
import { ExecutionRemoveDialog } from "./execution-remove-dialog";
import { ExecutionRemoved } from "./execution-removed";
import { ReportDialog } from "./report-dialog";
import { StopDialog } from "./stop-dialog";

interface ExecutionLiveProps {
  client: ApiClient;
  executionId: string;
}

export function ExecutionLive({ client, executionId }: ExecutionLiveProps): JSX.Element {
  const live = useExecution(client, executionId);
  const view = stateOf(live);
  const ticking = live.status === "live" && view !== undefined && !isFinished(view.execution.state);
  const now = useNow(ticking);
  const [stopping, setStopping] = useState(false);
  const [reporting, setReporting] = useState(false);
  const [removing, setRemoving] = useState(false);
  const { navigate } = useRoute();

  if (view?.removed === true) {
    return <ExecutionRemoved project={view.execution.project} />;
  }
  return (
    <div className="page">
      <ConnectionBanner live={live} />
      {view !== undefined && (
        <ExecutionOverview
          view={view}
          now={now}
          onStop={() => setStopping(true)}
          onReport={() => setReporting(true)}
          onRemove={() => setRemoving(true)}
        />
      )}
      {stopping &&
        view !== undefined &&
        executionActions(view.execution.state).includes("stop") && (
          <StopDialog
            execution={view.execution}
            onClose={() => setStopping(false)}
            onStop={async () => {
              await client.cancelExecution(executionId);
            }}
          />
        )}
      {removing &&
        view !== undefined &&
        executionActions(view.execution.state).includes("remove") && (
          <ExecutionRemoveDialog
            execution={view.execution}
            onClose={() => setRemoving(false)}
            onRemove={async () => {
              await client.deleteExecution(executionId);
              navigate({ page: "project", name: view.execution.project, tab: "executions" });
            }}
          />
        )}
      {reporting && view !== undefined && (
        <ReportDialog
          client={client}
          execution={view.execution}
          onClose={() => setReporting(false)}
        />
      )}
    </div>
  );
}
