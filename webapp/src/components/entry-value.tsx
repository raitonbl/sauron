import type { JSX } from "react";
import type { Entry } from "../api/types";
import { formatValue } from "../lib/configuration";
import { Icon } from "./icon";
import { MaskedValue } from "./masked-value";

interface EntryValueProps {
  entry: Entry;
}

export function EntryValue({ entry }: EntryValueProps): JSX.Element {
  if (entry.sensitive === true) {
    return <MaskedValue />;
  }
  const { value } = entry;
  if (value === true) {
    return (
      <span className="entry-on">
        <Icon name="check" size={13} />
        ON
      </span>
    );
  }
  if (value === false) {
    return <span className="entry-off">OFF</span>;
  }
  if (Array.isArray(value)) {
    return (
      <span className="entry-list">
        {value.map((item) => (
          <span key={String(item)} className="entry-chip">
            {String(item)}
          </span>
        ))}
      </span>
    );
  }
  return <span className="entry-value">{formatValue(value, entry.key)}</span>;
}
