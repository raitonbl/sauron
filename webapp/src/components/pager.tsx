import type { JSX } from "react";
import { IconButton } from "./icon-button";

interface PagerProps {
  // Names what is paged, as "Executions".
  label: string;
  // Index of the page's first item, from 0.
  offset: number;
  limit: number;
  total: number;
  onChange: (offset: number) => void;
}

export function Pager({ label, offset, limit, total, onChange }: PagerProps): JSX.Element | null {
  if (total === 0) {
    return null;
  }
  const last = Math.min(offset + limit, total);
  return (
    <nav aria-label={`${label} pages`} className="pager">
      <span className="pager-range">{`${offset + 1} to ${last} of ${total}`}</span>
      <IconButton
        icon="back"
        label="Previous page"
        disabled={offset === 0}
        onClick={() => onChange(Math.max(0, offset - limit))}
      />
      <IconButton
        icon="arrow"
        label="Next page"
        disabled={last >= total}
        onClick={() => onChange(offset + limit)}
      />
    </nav>
  );
}
