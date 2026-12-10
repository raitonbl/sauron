import type { JSX } from "react";
import type { ScenarioCount } from "../api/types";
import { COUNT_ORDER } from "../lib/format";
import { Icon } from "./icon";
import { STATE_ICONS } from "./state-badge";

interface CountChipsProps {
  count: ScenarioCount;
  // Names the list, as "Scenarios".
  label: string;
}

// Each state with scenarios as its icon and number, coloured as its badge; the word is for screen readers.
export function CountChips({ count, label }: CountChipsProps): JSX.Element {
  return (
    <ul aria-label={label} className="count-chips">
      {COUNT_ORDER.filter((state) => count[state] > 0).map((state) => (
        <li key={state} className={`count-chip count-chip-${state.toLowerCase()}`} title={state}>
          <Icon name={STATE_ICONS[state]} size={12} />
          {count[state]}
          <span className="visually-hidden"> {state.toLowerCase()}</span>
        </li>
      ))}
    </ul>
  );
}
