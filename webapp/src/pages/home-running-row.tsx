import { type JSX, useId } from "react";
import type { Execution } from "../api/types";
import { Button } from "../components/button";
import { CountChips } from "../components/count-chips";
import { CountsBar } from "../components/counts-bar";
import { Icon } from "../components/icon";
import { Link } from "../components/link";
import { StateBadge } from "../components/state-badge";
import { displayName, executionActions, executionCountsText } from "../lib/execution";
import { clock, countsLabel, elapsed } from "../lib/format";

interface HomeRunningRowProps {
  execution: Execution;
  now: number;
  onStop: () => void;
}

export function HomeRunningRow({ execution, now, onStop }: HomeRunningRowProps): JSX.Element {
  const titleId = useId();
  const time = clock(elapsed(execution.startDate, execution.completionDate, now) ?? 0, "hms");
  return (
    <article aria-labelledby={titleId} className="running-row">
      <div className="running-row-name">
        <h3 id={titleId} className="running-row-title">
          {displayName(execution)}
        </h3>
        <span className="running-row-project">{execution.project}</span>
      </div>
      <StateBadge state={execution.state} />
      <div className="running-row-counts">
        <CountsBar count={execution.scenarioCount} label={countsLabel(execution.scenarioCount)} />
        {execution.state === "CANCELLING" ? (
          <span>{executionCountsText(execution)}</span>
        ) : (
          <CountChips count={execution.scenarioCount} label="Scenario counts" />
        )}
      </div>
      <span className="running-row-clock">
        <Icon name="clock" size={14} />
        {time}
      </span>
      <div className="running-row-actions">
        <Link to={{ page: "execution", executionId: execution.id }} className="button">
          <Icon name="arrow" size={15} />
          Open
        </Link>
        {executionActions(execution.state).includes("stop") && (
          <Button variant="destructive" icon="stop" onClick={onStop}>
            Stop
          </Button>
        )}
      </div>
    </article>
  );
}
