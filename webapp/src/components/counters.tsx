import type { JSX } from "react";
import type { ScenarioCount } from "../api/types";
import { LIVE_COUNTERS } from "../lib/execution";
import { Icon } from "./icon";
import { STATE_ICONS } from "./state-badge";

interface CountersProps {
  count: ScenarioCount;
  // Names the card, as "Scenario counts".
  label: string;
}

// A state with a count shows large; states at zero share one quiet line below.
export function Counters({ count, label }: CountersProps): JSX.Element {
  const counted = LIVE_COUNTERS.filter((state) => count[state] > 0);
  const zero = LIVE_COUNTERS.filter((state) => count[state] === 0);
  return (
    <section aria-label={label} className="counters">
      {counted.length > 0 && (
        <dl className="counters-counted">
          {counted.map((state) => (
            <div key={state} className="counter">
              <dt className="label counter-label">
                <Icon name={STATE_ICONS[state]} size={12} />
                {state}
              </dt>
              <dd className={`counter-value counter-${state.toLowerCase()}`}>{count[state]}</dd>
            </div>
          ))}
        </dl>
      )}
      {zero.length > 0 && (
        <ul aria-label="States with no scenarios" className="label counters-zero">
          {zero.map((state) => (
            <li key={state}>
              <Icon name={STATE_ICONS[state]} size={12} />0 {state}
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
