import type { JSX } from "react";
import type { Step } from "../api/types";
import { Icon } from "../components/icon";
import { stepMarker, stepProgress, stepStatus } from "../lib/scenario";

interface StepTimelineProps {
  steps: readonly Step[];
  now: number;
}

// The expected/got grid when the step reports either side, else its error.
function outcome(step: Step): JSX.Element | null {
  if (step.expected !== undefined || step.actual !== undefined) {
    return (
      <dl className="step-outcome">
        <div>
          <dt>expected</dt>
          <dd>{step.expected ?? ""}</dd>
        </div>
        <div>
          <dt>got</dt>
          <dd className="step-outcome-got">{step.actual ?? ""}</dd>
        </div>
      </dl>
    );
  }
  return step.error === undefined ? null : <pre className="step-error">{step.error}</pre>;
}

export function StepTimeline({ steps, now }: StepTimelineProps): JSX.Element {
  return (
    <ol className="step-timeline">
      {steps.map((step, i) => {
        const marker = stepMarker(step);
        const status = stepStatus(step, now);
        const progress = stepProgress(step);
        return (
          <li key={step.index} className={`scenario-step step-${marker}`}>
            <span className="step-rail">
              <span className="step-marker">
                {marker === "passed" && <Icon name="check" size={14} />}
                {marker === "failed" && <Icon name="close" size={14} />}
              </span>
              {i < steps.length - 1 && <span aria-hidden="true" className="step-line" />}
            </span>
            <div className="step-body">
              <div className="step-head">
                <span className="step-text">
                  <strong className="step-keyword">{step.keyword}</strong> {step.text}
                </span>
                <span className="step-status">
                  {status.word}
                  {status.time !== undefined && (
                    <>
                      {" · "}
                      <span className="step-time">{status.time}</span>
                    </>
                  )}
                </span>
              </div>
              {progress !== undefined && <span className="step-progress">{progress}</span>}
              {marker === "failed" && outcome(step)}
            </div>
          </li>
        );
      })}
    </ol>
  );
}
