import type { JSX } from "react";

interface ChipProps {
  label: string;
  count?: number;
  pressed: boolean;
  onPress: () => void;
}

export function Chip({ label, count, pressed, onPress }: ChipProps): JSX.Element {
  return (
    <button type="button" className="chip" aria-pressed={pressed} onClick={onPress}>
      {label}
      {count !== undefined && <span className="chip-count">{count}</span>}
    </button>
  );
}
