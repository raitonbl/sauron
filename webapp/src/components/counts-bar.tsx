import type { JSX } from "react";
import type { ScenarioCount, ScenarioState } from "../api/types";

interface CountsBarProps {
  count: ScenarioCount;
  label: string;
}

const ORDER: readonly ScenarioState[] = [
  "PASSED",
  "FAILED",
  "ERRORED",
  "CANCELLED",
  "SKIPPED",
  "RUNNING",
  "WAITING",
];

export function CountsBar({ count, label }: CountsBarProps): JSX.Element {
  return (
    <div role="img" aria-label={label} className="counts-bar">
      {ORDER.filter((state) => count[state] > 0).map((state) => (
        <div
          key={state}
          className={`counts-bar-part counts-bar-${state.toLowerCase()}`}
          style={{ flexGrow: count[state] }}
        />
      ))}
    </div>
  );
}
