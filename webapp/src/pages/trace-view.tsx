import { type JSX, useState } from "react";
import type { Trace } from "../api/types";
import { offsetPercent, stepLabel, traceSummary } from "../lib/trace";
import { TraceRow } from "./trace-row";

interface TraceViewProps {
  scenarioName: string;
  trace: Trace | undefined;
}

const OUTSIDE = -1;

export function TraceView({ scenarioName, trace }: TraceViewProps): JSX.Element {
  const [open, setOpen] = useState<ReadonlySet<number>>(new Set());
  const toggle = (key: number): void =>
    setOpen((keys) => {
      const next = new Set(keys);
      if (!next.delete(key)) {
        next.add(key);
      }
      return next;
    });
  const outside = trace?.request ?? [];
  return (
    <>
      <section className="feature-hero">
        <h1 className="page-title">Traces</h1>
        <p className="home-lead">{scenarioName}</p>
        {trace !== undefined && (
          <p className="muted">{`${traceSummary(trace)} Select a step to see its requests.`}</p>
        )}
      </section>
      {trace === undefined ? (
        <p className="muted">No trace yet.</p>
      ) : (
        <table className="trace-table">
          <thead>
            <tr>
              <th scope="col">STEP</th>
              <th scope="col">WHEN IT RAN</th>
              <th scope="col">DURATION</th>
            </tr>
          </thead>
          <tbody>
            {(trace.step ?? []).map((step) => (
              <TraceRow
                key={step.index}
                label={stepLabel(step)}
                {...(step.startDate === undefined || step.duration === undefined
                  ? {}
                  : { bar: offsetPercent(trace, step.startDate, step.duration) })}
                {...(step.duration === undefined ? {} : { duration: step.duration })}
                requests={step.request ?? []}
                expanded={open.has(step.index)}
                onToggle={() => toggle(step.index)}
              />
            ))}
            {outside.length > 0 && (
              <TraceRow
                label="Outside any step"
                requests={outside}
                expanded={open.has(OUTSIDE)}
                onToggle={() => toggle(OUTSIDE)}
              />
            )}
          </tbody>
        </table>
      )}
    </>
  );
}
