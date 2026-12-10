import type { JSX } from "react";
import type { Route } from "../lib/route";
import { Link } from "./link";

interface TabsProps {
  // Names the group, as "Project sections".
  label: string;
  tabs: readonly { label: string; to: Route; current: boolean }[];
}

// Underline tabs: the sections of one thing, each its own route.
export function Tabs({ label, tabs }: TabsProps): JSX.Element {
  return (
    <nav aria-label={label} className="tabs">
      {tabs.map((t) => (
        <Link key={t.label} to={t.to} className="tab" current={t.current ? "page" : undefined}>
          {t.label}
        </Link>
      ))}
    </nav>
  );
}
