import type { JSX } from "react";
import type { ScenarioCount } from "../api/types";

interface CountsBarProps {
  count: ScenarioCount;
  label: string;
}

export function CountsBar({ count, label }: CountsBarProps): JSX.Element {
  // The boards draw four segments: errored counts as failed, skipped and cancelled as pending.
  const parts = [
    ["passed", count.PASSED],
    ["failed", count.FAILED + count.ERRORED],
    ["running", count.RUNNING],
    ["pending", count.PENDING + count.SKIPPED + count.CANCELLED],
  ] as const;
  return (
    <div role="img" aria-label={label} className="counts-bar">
      {parts
        .filter(([, n]) => n > 0)
        .map(([name, n]) => (
          <div
            key={name}
            className={`counts-bar-part counts-bar-${name}`}
            style={{ flexGrow: n }}
          />
        ))}
    </div>
  );
}
