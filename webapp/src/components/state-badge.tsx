import type { JSX } from "react";
import type { ExecutionState, ScenarioState } from "../api/types";

interface StateBadgeProps {
  state: ExecutionState | ScenarioState;
}

export function StateBadge({ state }: StateBadgeProps): JSX.Element {
  return (
    <span className={`badge badge-${state.toLowerCase()}`}>
      {state === "RUNNING" && <span aria-hidden="true" className="badge-dot" />}
      {state}
    </span>
  );
}
