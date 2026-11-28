import type { JSX } from "react";

interface StepBarProps {
  position: number;
  stepCount: number;
}

const partOf = (index: number, position: number): string => {
  if (index < position - 1) {
    return "step-bar-part step-bar-done";
  }
  return index === position - 1 ? "step-bar-part step-bar-current" : "step-bar-part";
};

export function StepBar({ position, stepCount }: StepBarProps): JSX.Element {
  return (
    <span role="img" aria-label={`Step ${position} of ${stepCount}`} className="step-bar">
      {Array.from({ length: stepCount }, (_, i) => (
        // biome-ignore lint/suspicious/noArrayIndexKey: a step's place is its identity.
        <span key={i} className={partOf(i, position)} />
      ))}
    </span>
  );
}
