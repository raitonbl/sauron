import { type JSX, useId } from "react";
import type { Execution } from "../api/types";
import { CountsBar } from "../components/counts-bar";
import { Link } from "../components/link";
import { StateBadge } from "../components/state-badge";
import { displayName, executionActions, executionCountsText } from "../lib/execution";
import { clock, countsLabel, elapsed } from "../lib/format";

interface ExecutionCardProps {
  execution: Execution;
  now: number;
  onStop: () => void;
  onRemove: () => void;
}

export function ExecutionCard({
  execution,
  now,
  onStop,
  onRemove,
}: ExecutionCardProps): JSX.Element {
  const titleId = useId();
  const actions = executionActions(execution.state);
  const running = execution.state === "RUNNING" || execution.state === "STARTING";
  const time = clock(elapsed(execution.startDate, execution.completionDate, now) ?? 0, "hms");
  return (
    <article
      aria-labelledby={titleId}
      className={running ? "execution-card execution-card-running" : "execution-card"}
    >
      <div className="execution-card-head">
        <h3 id={titleId} className="execution-card-title">
          {displayName(execution)}
        </h3>
        <StateBadge state={execution.state} />
      </div>
      <p className="execution-card-path">{execution.path}</p>
      <CountsBar count={execution.scenarioCount} label={countsLabel(execution.scenarioCount)} />
      <p className="execution-card-counts">
        <span>{executionCountsText(execution)}</span>
        <span className="execution-clock">{time}</span>
      </p>
      <div className="execution-card-actions">
        <Link to={{ page: "execution", executionId: execution.id }} className="button">
          Open
        </Link>
        {actions.includes("stop") && (
          <button type="button" className="button button-danger" onClick={onStop}>
            Stop
          </button>
        )}
        {actions.includes("remove") && (
          <button type="button" className="button button-danger" onClick={onRemove}>
            Remove
          </button>
        )}
      </div>
    </article>
  );
}
