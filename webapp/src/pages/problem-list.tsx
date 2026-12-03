import type { JSX } from "react";
import { Icon } from "../components/icon";
import type { ProblemLine } from "../state/files";

interface ProblemListProps {
  title: string;
  problems: readonly ProblemLine[];
  // Opens the problem's file at its line.
  onPick: (problem: ProblemLine) => void;
  // A notice does not stop a run.
  notice?: boolean;
}

export function ProblemList({
  title,
  problems,
  onPick,
  notice = false,
}: ProblemListProps): JSX.Element | null {
  if (problems.length === 0) {
    return null;
  }
  return (
    <section
      className={notice ? "wizard-problems wizard-problems-notice" : "wizard-problems"}
      aria-label={title}
    >
      <h3 className="wizard-problems-title">
        <Icon name="warning" />
        {title}
      </h3>
      <ul>
        {problems.map((p) => (
          <li key={`${p.type} ${p.where} ${p.reason}`}>
            <button type="button" className="wizard-problem" onClick={() => onPick(p)}>
              <span className="wizard-problem-type">{p.type}</span>
              <span className="wizard-problem-where">{p.where}</span>
              <span className="wizard-problem-reason">{p.reason}</span>
            </button>
          </li>
        ))}
      </ul>
    </section>
  );
}
