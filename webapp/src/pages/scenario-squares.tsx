import type { JSX } from "react";
import type { ScenarioSummary } from "../api/types";
import { Link } from "../components/link";

interface ScenarioSquaresProps {
  scenarios: readonly ScenarioSummary[];
  label: string;
  className?: string;
  // Set to make each square a link to its scenario.
  executionId?: string;
}

export function ScenarioSquares({
  scenarios,
  label,
  className,
  executionId,
}: ScenarioSquaresProps): JSX.Element {
  return (
    <ul aria-label={label} className={className === undefined ? "squares" : `squares ${className}`}>
      {scenarios.map((s) => {
        const square = `square square-${s.state.toLowerCase()}`;
        const text = `${s.name}, ${s.state}`;
        return (
          <li key={s.id} className={executionId === undefined ? square : undefined}>
            {executionId === undefined ? (
              <span className="visually-hidden">{text}</span>
            ) : (
              // Out of the tab order: the feature link and its rows reach each scenario by keyboard.
              <Link
                to={{ page: "scenario", executionId, scenarioId: s.id }}
                className={square}
                tabIndex={-1}
              >
                <span className="visually-hidden">{text}</span>
              </Link>
            )}
          </li>
        );
      })}
    </ul>
  );
}
