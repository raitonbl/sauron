import type { JSX } from "react";
import type { Route } from "../lib/route";
import { Icon, type IconName } from "./icon";
import { Link } from "./link";

interface NavProps {
  route: Route;
}

type Section = "home" | "vocabulary" | "configuration" | "plugins";

const SECTIONS: readonly { section: Section; label: string; icon: IconName; to: Route }[] = [
  { section: "home", label: "Home", icon: "home", to: { page: "home" } },
  { section: "vocabulary", label: "Vocabulary", icon: "book", to: { page: "vocabulary" } },
  {
    section: "configuration",
    label: "Configuration",
    icon: "sliders",
    to: { page: "configuration" },
  },
  { section: "plugins", label: "Plugins", icon: "plug", to: { page: "plugins" } },
];

function sectionOf(route: Route): Section | undefined {
  switch (route.page) {
    case "home":
    case "execution":
    case "feature":
    case "scenario":
    case "logs":
    case "traces":
      return "home";
    case "vocabulary":
    case "vocabulary-types":
      return "vocabulary";
    case "configuration":
    case "plugins":
      return route.page;
    case "not-found":
      return undefined;
  }
}

export function Nav({ route }: NavProps): JSX.Element {
  const active = sectionOf(route);
  return (
    <nav aria-label="Sections" className="nav">
      {SECTIONS.map(({ section, label, icon, to }) => (
        <Link key={section} to={to} className="nav-link" current={section === active}>
          <Icon name={icon} />
          {label}
        </Link>
      ))}
    </nav>
  );
}
