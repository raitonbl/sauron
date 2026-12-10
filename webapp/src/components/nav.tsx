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
    case "add-project":
    case "project":
    case "run":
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

// The section stays marked on the pages below it; only its own page is "page", the rest "true".
function currentOf(section: Section, to: Route, route: Route): "page" | "true" | undefined {
  if (section !== sectionOf(route)) {
    return undefined;
  }
  return to.page === route.page ? "page" : "true";
}

export function Nav({ route }: NavProps): JSX.Element {
  return (
    <nav aria-label="Sections" className="nav">
      {SECTIONS.map(({ section, label, icon, to }) => (
        <Link key={section} to={to} className="nav-link" current={currentOf(section, to, route)}>
          <Icon name={icon} size={15} />
          {label}
        </Link>
      ))}
    </nav>
  );
}
