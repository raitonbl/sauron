import type { JSX } from "react";
import type { ExecutionState, ScenarioState } from "../api/types";
import { type StateWord, stateWord } from "../lib/execution";
import { Icon, type IconName } from "./icon";

// No two statuses share an icon and a colour, so none is told apart by colour alone.
export const STATE_ICONS: Record<StateWord, IconName> = {
  STARTING: "clock",
  PENDING: "clock",
  RUNNING: "play",
  PASSED: "check",
  FAILED: "close",
  ERRORED: "warning",
  SKIPPED: "skip",
  CANCELLING: "circle-slash",
  CANCELLED: "circle-slash",
};

interface StateBadgeProps {
  state: ExecutionState | ScenarioState;
}

export function StateBadge({ state }: StateBadgeProps): JSX.Element {
  const word = stateWord(state);
  return (
    <span className={`badge badge-${word.toLowerCase()}`}>
      <Icon name={STATE_ICONS[word]} size={12} />
      {word}
    </span>
  );
}
