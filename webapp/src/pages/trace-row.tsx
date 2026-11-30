import type { JSX } from "react";
import type { TraceRequest } from "../api/types";
import { span } from "../lib/format";
import { isFailedRequest, requestsSummary } from "../lib/trace";

interface TraceRowProps {
  label: string;
  bar?: { left: number; width: number };
  duration?: number;
  requests: readonly TraceRequest[];
  expanded: boolean;
  onToggle: () => void;
}

export function TraceRow({
  label,
  bar,
  duration,
  requests,
  expanded,
  onToggle,
}: TraceRowProps): JSX.Element {
  const summary = requestsSummary(requests);
  return (
    <li>
      <div className={expanded ? "trace-row trace-row-open" : "trace-row"}>
        <button
          type="button"
          className="trace-step"
          title={label}
          aria-expanded={expanded}
          onClick={onToggle}
        >
          {label}
        </button>
        <span className="trace-track">
          {bar !== undefined && (
            <span
              className="trace-bar"
              style={{ marginLeft: `${bar.left}%`, width: `${bar.width}%` }}
            />
          )}
        </span>
        <span className="trace-duration">{duration === undefined ? "" : span(duration)}</span>
      </div>
      {expanded && (
        <div className="trace-requests">
          <p className="trace-requests-summary">
            {summary.all}
            {summary.failed > 0 && (
              <>
                {", "}
                <strong className="trace-requests-failed">{`${summary.failed} failed`}</strong>
              </>
            )}
          </p>
          {requests.map((r, i) => (
            // biome-ignore lint/suspicious/noArrayIndexKey: a trace's requests never move.
            <div key={i} className="trace-request">
              <span className="trace-method">{r.method}</span>
              <span className={isFailedRequest(r) ? "trace-status trace-failed" : "trace-status"}>
                {r.status === undefined ? "—" : r.status}
              </span>
              <span className="trace-request-duration">{span(r.duration)}</span>
              <span className="trace-url">{r.url ?? ""}</span>
            </div>
          ))}
        </div>
      )}
    </li>
  );
}
