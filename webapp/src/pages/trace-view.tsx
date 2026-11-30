import { type JSX, useState } from "react";
import type { Trace } from "../api/types";
import { offsetPercent, requestLabel, stepLabel, traceSummary } from "../lib/trace";
import { TraceRow } from "./trace-row";

interface TraceViewProps {
  scenarioName: string;
  trace: Trace | undefined;
}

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
      <section className="record-hero">
        <h1 className="page-title page-title-s">Traces</h1>
        <p className="page-lead page-lead-s">{scenarioName}</p>
        {trace !== undefined && (
          <p className="trace-summary">{`${traceSummary(trace)} Select a step to see its requests.`}</p>
        )}
      </section>
      {trace === undefined ? (
        <p className="muted">No trace yet.</p>
      ) : (
        <div className="trace-card">
          <div className="trace-grid">
            <div className="trace-head" aria-hidden="true">
              <span>STEP</span>
              <span>WHEN IT RAN</span>
              <span>DURATION</span>
            </div>
            <ol className="trace-rows" aria-label="Steps and requests">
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
              {/* A request outside every step is its own timed row, keyed below the step indexes. */}
              {outside.map((request, i) => (
                <TraceRow
                  // biome-ignore lint/suspicious/noArrayIndexKey: a trace's requests never move.
                  key={`outside-${i}`}
                  label={requestLabel(request)}
                  {...(request.startDate === undefined
                    ? {}
                    : { bar: offsetPercent(trace, request.startDate, request.duration) })}
                  duration={request.duration}
                  requests={[request]}
                  expanded={open.has(-1 - i)}
                  onToggle={() => toggle(-1 - i)}
                />
              ))}
            </ol>
          </div>
        </div>
      )}
    </>
  );
}
