import type { JSX } from "react";
import { Icon } from "./icon";

export function MaskedValue(): JSX.Element {
  return (
    <span role="img" aria-label="Hidden value" className="masked">
      <Icon name="lock" size={14} />
      *****
    </span>
  );
}
