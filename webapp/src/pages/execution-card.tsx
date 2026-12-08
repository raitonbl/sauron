import { type JSX, useId } from "react";
import type { Execution } from "../api/types";
import { CountsBar } from "../components/counts-bar";
import { Icon } from "../components/icon";
import { Link } from "../components/link";
import { StateBadge } from "../components/state-badge";
import { displayName, executionActions, executionCountsText, scopeText } from "../lib/execution";
import { clock, countsLabel, elapsed } from "../lib/format";
import { isFinished } from "../state/execution";

interface ExecutionCardProps {
  execution: Execution;
  now: number;
  // Home's Running now lists executions of every project: the card names and links its own.
  showProject?: boolean;
  onStop: () => void;
  // Absent where the card lists only executions that run.
  onRemove?: () => void;
  onReport?: () => void;
}

export function ExecutionCard({
  execution,
  now,
  showProject = false,
  onStop,
  onRemove,
  onReport,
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
        <h2 id={titleId} className="execution-card-title">
          {displayName(execution)}
        </h2>
        <StateBadge state={execution.state} />
      </div>
      {execution.description !== undefined && (
        <p className="execution-description">{execution.description}</p>
      )}
      <p className="execution-card-path">
        <Icon name="folder" size={16} />
        {showProject ? (
          <Link to={{ page: "project", name: execution.project, tab: "executions" }}>
            {execution.project}
          </Link>
        ) : (
          <span>{execution.path}</span>
        )}
        {execution.commit !== undefined && (
          <code className="execution-commit" title={execution.commit}>
            {execution.commit.slice(0, 7)}
          </code>
        )}
      </p>
      <p className="execution-card-scope">{scopeText(execution)}</p>
      <CountsBar count={execution.scenarioCount} label={countsLabel(execution.scenarioCount)} />
      <p className="execution-card-counts">
        <span>{executionCountsText(execution)}</span>
        <span
          className={
            isFinished(execution.state) ? "execution-clock execution-clock-done" : "execution-clock"
          }
        >
          <Icon name="clock" size={15} />
          {time}
        </span>
      </p>
      <div className="execution-card-actions">
        <Link to={{ page: "execution", executionId: execution.id }} className="button">
          <Icon name="arrow" />
          Open
        </Link>
        {isFinished(execution.state) && onReport !== undefined && (
          <button type="button" className="button" onClick={onReport}>
            <Icon name="logs" />
            Report
          </button>
        )}
        {actions.includes("retry") && (
          <Link
            to={{ page: "run", name: execution.project, from: execution.id }}
            ariaLabel={`Retry: open New execution with the scenarios, parameter values and concurrency of ${execution.name}`}
            className="button"
          >
            <Icon name="retry" />
            Retry
          </Link>
        )}
        {actions.includes("stop") && (
          <button type="button" className="button button-danger" onClick={onStop}>
            <Icon name="stop" />
            Stop
          </button>
        )}
        {actions.includes("remove") && onRemove !== undefined && (
          <button type="button" className="button" onClick={onRemove}>
            <Icon name="trash" />
            Remove
          </button>
        )}
      </div>
    </article>
  );
}
