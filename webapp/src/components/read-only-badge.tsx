import type { JSX } from "react";
import { Icon } from "./icon";

export function ReadOnlyBadge(): JSX.Element {
  return (
    <span className="read-only-badge">
      <Icon name="lock" size={13} />
      READ ONLY
    </span>
  );
}
