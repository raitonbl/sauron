import { type JSX, useState } from "react";
import type { ApiClient } from "../api/client";
import type { Execution } from "../api/types";
import { CountChips } from "../components/count-chips";
import { DataTable, type DataTableColumn } from "../components/data-table";
import { EmptyState } from "../components/empty-state";
import { Icon } from "../components/icon";
import { IconButton } from "../components/icon-button";
import { Link } from "../components/link";
import { StateBadge } from "../components/state-badge";
import { useResource } from "../hooks/use-resource";
import { displayName, executionActions } from "../lib/execution";
import { clock, elapsed } from "../lib/format";
import { filterExecutions, keptText, resultLine, scopeLine, startedText } from "../lib/history";
import { retention } from "../lib/project";
import { isFinished } from "../state/execution";
import type { ExecutionList } from "../state/home";
import { RemoveExecutionDialog } from "./remove-execution-dialog";
import { ReportDialog } from "./report-dialog";
import { StopDialog } from "./stop-dialog";

interface ProjectExecutionsProps {
  client: ApiClient;
  executions: ExecutionList;
  now: number;
}

const started = (e: Execution, now: number): string =>
  startedText(e.startDate ?? e.creationDate, now);

export function ProjectExecutions({
  client,
  executions,
  now,
}: ProjectExecutionsProps): JSX.Element {
  const [query, setQuery] = useState("");
  const [stopId, setStopId] = useState<string>();
  const [reportId, setReportId] = useState<string>();
  const [removeId, setRemoveId] = useState<string>();
  // Derived from the live list, so a dialog shows the current counts and leaves with its row.
  const stopping = executions.find((e) => e.id === stopId);
  const reporting = executions.find((e) => e.id === reportId);
  const removing = executions.find((e) => e.id === removeId);
  // The retention sentence names the configuration's limit; it says less when it cannot read it.
  const configuration = useResource("configuration", () => client.listConfiguration());
  const kept = configuration.status === "ready" ? retention(configuration.value.items) : {};

  if (executions.length === 0) {
    return (
      <section className="project-panel" aria-labelledby="executions-title">
        <div className="project-panel-head">
          <h2 id="executions-title" className="project-panel-title">
            Executions
          </h2>
          <p className="muted project-panel-lead">
            Newest first. Each one keeps the commit it ran on and the scenarios it was given.
          </p>
        </div>
        <EmptyState icon="play" title="No executions yet">
          Run this project to start its first one. Its history is kept here.
        </EmptyState>
      </section>
    );
  }

  const shown = filterExecutions(executions, query);
  const columns: readonly DataTableColumn<Execution>[] = [
    { head: "Status", cell: (e) => <StateBadge state={e.state} /> },
    {
      head: "Name",
      cell: (e) => (
        <>
          <Link to={{ page: "execution", executionId: e.id }} className="project-execution-name">
            {displayName(e)}
          </Link>
          {e.description !== undefined && (
            <span className="muted project-execution-description">{e.description}</span>
          )}
        </>
      ),
    },
    { head: "Scope", cell: scopeLine },
    {
      head: "Commit",
      cell: (e) =>
        e.commit !== undefined && (
          <code className="muted" title={e.commit}>
            {e.commit.slice(0, 7)}
          </code>
        ),
    },
    {
      head: "Started",
      cell: (e) => <time dateTime={e.startDate ?? e.creationDate}>{started(e, now)}</time>,
    },
    {
      head: "Duration",
      cell: (e) => (
        <span className="project-execution-clock">
          {clock(elapsed(e.startDate, e.completionDate, now) ?? 0, "hms")}
        </span>
      ),
    },
    {
      head: "Result",
      cell: (e) =>
        e.state === "CANCELLING" || (e.state === "ERRORED" && e.error !== undefined) ? (
          <span className="muted">{resultLine(e)}</span>
        ) : (
          <CountChips count={e.scenarioCount} label="Scenario counts" />
        ),
    },
  ];

  return (
    <section className="project-panel" aria-labelledby="executions-title">
      <h2 id="executions-title" className="visually-hidden">
        Executions
      </h2>
      <div className="project-toolbar">
        <label className="project-search">
          <Icon name="search" size={15} />
          <input
            type="search"
            className="project-search-input"
            aria-label="Filter executions"
            placeholder="Filter by name or status"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
          />
        </label>
        <p className="muted project-retention">
          {keptText(executions, kept.records)}{" "}
          <Link to={{ page: "configuration" }}>Set in Configuration</Link>
        </p>
      </div>
      {shown.length === 0 ? (
        <p className="muted">No execution matches.</p>
      ) : (
        <DataTable
          caption="Executions"
          columns={columns}
          rows={shown}
          rowKey={(e) => e.id}
          actions={(e) => {
            const name = displayName(e);
            const can = executionActions(e.state);
            return (
              <>
                <Link
                  to={{ page: "execution", executionId: e.id }}
                  className="icon-button"
                  ariaLabel={`Open ${name}`}
                >
                  <Icon name="arrow" size={15} />
                </Link>
                {can.includes("stop") && (
                  <IconButton
                    icon="stop"
                    label={`Stop ${name}`}
                    destructive
                    onClick={() => setStopId(e.id)}
                  />
                )}
                {isFinished(e.state) && (
                  <IconButton
                    icon="logs"
                    label={`Report of ${name}`}
                    onClick={() => setReportId(e.id)}
                  />
                )}
                {can.includes("remove") && (
                  <IconButton
                    icon="trash"
                    // Two executions may share a name: the start tells them apart.
                    label={`Remove ${name}, ${started(e, now)}`}
                    onClick={() => setRemoveId(e.id)}
                  />
                )}
              </>
            );
          }}
        />
      )}
      <p className="muted project-retention">
        Newest first, with those sauron run -p started. A run of a folder or a Git repository keeps
        none.
      </p>
      {reporting !== undefined && (
        <ReportDialog
          client={client}
          execution={reporting}
          onClose={() => setReportId(undefined)}
        />
      )}
      {stopping !== undefined && (
        <StopDialog
          execution={stopping}
          onClose={() => setStopId(undefined)}
          onStop={async () => {
            await client.cancelExecution(stopping.id);
          }}
        />
      )}
      {removing !== undefined && (
        <RemoveExecutionDialog
          execution={removing}
          onClose={() => setRemoveId(undefined)}
          // The row leaves on ExecutionDeleteEvent, not here.
          onRemove={() => client.deleteExecution(removing.id)}
        />
      )}
    </section>
  );
}
