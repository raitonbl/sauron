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
  return (
    <>
      <tr className="trace-row">
        <td>
          <button type="button" className="trace-step" aria-expanded={expanded} onClick={onToggle}>
            {label}
          </button>
        </td>
        <td className="trace-when">
          {bar !== undefined && (
            <span className="trace-track">
              <span
                className="trace-bar"
                style={{ left: `${bar.left}%`, width: `${bar.width}%` }}
              />
            </span>
          )}
        </td>
        <td className="trace-duration">{duration === undefined ? "" : span(duration)}</td>
      </tr>
      {expanded && (
        <tr className="trace-requests">
          <td colSpan={3}>
            <p className="muted">{requestsSummary(requests)}</p>
            {requests.length > 0 && (
              <ul className="trace-request-list">
                {requests.map((r, i) => (
                  // biome-ignore lint/suspicious/noArrayIndexKey: a trace's requests never move.
                  <li key={i} className="trace-request">
                    <span className="trace-method">{r.method}</span>
                    <span
                      className={isFailedRequest(r) ? "trace-status trace-failed" : "trace-status"}
                    >
                      {r.status === undefined ? "—" : r.status}
                    </span>
                    <span className="trace-duration">{span(r.duration)}</span>
                    <span className="trace-url">{r.url ?? ""}</span>
                  </li>
                ))}
              </ul>
            )}
          </td>
        </tr>
      )}
    </>
  );
}
