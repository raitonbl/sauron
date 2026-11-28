import type { JSX } from "react";

export function MaskedValue(): JSX.Element {
  return (
    <span role="img" aria-label="Hidden value" className="masked">
      ****
    </span>
  );
}
