import type { JSX } from "react";
import type { Entry } from "../api/types";
import { formatValue } from "../lib/configuration";
import { MaskedValue } from "./masked-value";

interface EntryValueProps {
  entry: Entry;
}

export function EntryValue({ entry }: EntryValueProps): JSX.Element {
  return entry.sensitive === true ? (
    <MaskedValue />
  ) : (
    <span className="entry-value">{formatValue(entry.value)}</span>
  );
}
