import type { JSX, ReactNode } from "react";
import type { Info } from "../api/types";
import type { Route } from "../lib/route";
import { Link } from "./link";
import { Logo } from "./logo";
import { Nav } from "./nav";
import { ThemeToggle } from "./theme-toggle";

interface AppShellProps {
  info: Info;
  route: Route;
  children: ReactNode;
}

export function AppShell({ info, route, children }: AppShellProps): JSX.Element {
  return (
    <div className="app">
      <header className="app-header">
        <div className="app-header-inner">
          <Link to={{ page: "home" }} className="brand-link">
            <Logo size={26} />
            <span className="brand-name">sauron</span>
          </Link>
          <Nav route={route} />
          <span className="app-version">{info.version}</span>
          <ThemeToggle />
        </div>
      </header>
      <main className="app-main">{children}</main>
    </div>
  );
}
