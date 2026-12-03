import { type JSX, useState } from "react";
import type { ApiClient } from "../api/client";
import type { Project } from "../api/types";
import { ErrorNotice } from "../components/error-notice";
import { FilterInput } from "../components/filter-input";
import { Link } from "../components/link";
import { useResource } from "../hooks/use-resource";
import { durationText, plural } from "../lib/format";
import { retention } from "../lib/project";
import type { ExecutionList } from "../state/home";
import { ExecutionCard } from "./execution-card";
import { ReportDialog } from "./report-dialog";
import { StopDialog } from "./stop-dialog";

interface ProjectExecutionsProps {
  client: ApiClient;
  project: Project;
  executions: ExecutionList;
  now: number;
}

export function ProjectExecutions({
  client,
  project,
  executions,
  now,
}: ProjectExecutionsProps): JSX.Element {
  const [query, setQuery] = useState("");
  const [stopId, setStopId] = useState<string>();
  const [reportId, setReportId] = useState<string>();
  const [removeError, setRemoveError] = useState<unknown>();
  // Derived from the live list, so a dialog shows the current counts and leaves with its row.
  const stopping = executions.find((e) => e.id === stopId);
  const reporting = executions.find((e) => e.id === reportId);
  // The retention sentence names the configuration's figures; it says less when it cannot read them.
  const configuration = useResource("configuration", () => client.listConfiguration());
  const kept = configuration.status === "ready" ? retention(configuration.value.items) : {};
  const needle = query.trim().toLowerCase();
  const shown = executions.filter((e) => e.name.toLowerCase().includes(needle));

  // The row leaves on ExecutionDeleteEvent, not here.
  const remove = (id: string): void => {
    setRemoveError(undefined);
    client.deleteExecution(id).catch(setRemoveError);
  };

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
      {executions.length > 0 && (
        <FilterInput
          label="Filter executions"
          value={query}
          onChange={setQuery}
          placeholder="name"
        />
      )}
      {removeError !== undefined && <ErrorNotice error={removeError} />}
      {executions.length === 0 && (
        <p className="muted">No execution yet. Run {project.name} to start one.</p>
      )}
      {executions.length > 0 && shown.length === 0 && (
        <p className="muted">No execution matches.</p>
      )}
      <div className="execution-grid">
        {shown.map((e) => (
          <ExecutionCard
            key={e.id}
            execution={e}
            now={now}
            onStop={() => setStopId(e.id)}
            onRemove={() => remove(e.id)}
            onReport={() => setReportId(e.id)}
          />
        ))}
      </div>
      <p className="muted project-retention">
        {plural(executions.length, "execution", "executions")} kept.
        {kept.records !== undefined && kept.duration !== undefined && (
          <>
            {" "}
            An execution is removed once {kept.records} newer ones have finished, or{" "}
            {durationText(kept.duration)} after it finished.
          </>
        )}{" "}
        <Link to={{ page: "configuration" }}>Set in Configuration</Link>. Executions started from
        the command line are not listed.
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
    </section>
  );
}
