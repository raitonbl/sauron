import { Fragment, type JSX } from "react";
import type { Route } from "../lib/route";
import { Link } from "./link";

interface BreadcrumbProps {
  items: { label: string; to?: Route }[];
}

export function Breadcrumb({ items }: BreadcrumbProps): JSX.Element {
  return (
    <nav aria-label="Breadcrumb" className="breadcrumb">
      {items.map(({ label, to }, i) => (
        // biome-ignore lint/suspicious/noArrayIndexKey: a breadcrumb's items never move.
        <Fragment key={i}>
          {i > 0 && <span aria-hidden="true">/</span>}
          {to === undefined ? (
            <span className="breadcrumb-current">{label}</span>
          ) : (
            <Link to={to}>{label}</Link>
          )}
        </Fragment>
      ))}
    </nav>
  );
}
