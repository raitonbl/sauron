import { Fragment, type JSX } from "react";
import { Icon } from "../components/icon";
import { plural } from "../lib/format";

interface RetryDroppedProps {
  // The source's name, and its entries the project no longer has.
  source: string;
  dropped: readonly string[];
}

// An entry is shown as its file, then the scenario it names, split as a run splits it.
function entryParts(entry: string): { path: string; name?: string } {
  const at = entry.indexOf(".feature:");
  return at < 0
    ? { path: entry }
    : { path: entry.slice(0, at + ".feature".length), name: entry.slice(at + ".feature:".length) };
}

export function RetryDropped({ source, dropped }: RetryDroppedProps): JSX.Element {
  const parts = dropped.map(entryParts);
  const noun = parts.every((p) => p.name !== undefined)
    ? plural(dropped.length, "scenario", "scenarios")
    : plural(dropped.length, "selection", "selections");
  return (
    <div role="note" aria-label="Dropped" className="wizard-status retry-dropped">
      <span className="wizard-status-badge retry-dropped-badge">
        <Icon name="warning" size={13} />
        DROPPED
      </span>
      <span className="wizard-status-text">
        {noun} of {source} no longer {dropped.length === 1 ? "exists" : "exist"} and{" "}
        {dropped.length === 1 ? "was" : "were"} dropped from the selection:{" "}
        {parts.map((p, i) => (
          <Fragment key={dropped[i]}>
            {i > 0 && "; "}
            <code>{p.path}</code>
            {p.name !== undefined && `, ${p.name}`}
          </Fragment>
        ))}
        .
      </span>
    </div>
  );
}
