import type { JSX, MouseEvent, ReactNode } from "react";
import { useRoute } from "../hooks/use-route";
import { pathOf, type Route } from "../lib/route";

interface LinkProps {
  to: Route;
  children: ReactNode;
  className?: string;
  // "page" when the link is the page shown, "true" when the page shown is within the link's section.
  current?: "page" | "true";
  tabIndex?: number;
}

// A plain left click navigates in place; any other click keeps the browser's own behaviour.
const inPlace = (e: MouseEvent<HTMLAnchorElement>): boolean =>
  e.button === 0 && !e.defaultPrevented && !e.metaKey && !e.ctrlKey && !e.shiftKey && !e.altKey;

export function Link({ to, children, className, current, tabIndex }: LinkProps): JSX.Element {
  const { navigate } = useRoute();
  const onClick = (e: MouseEvent<HTMLAnchorElement>): void => {
    if (inPlace(e)) {
      e.preventDefault();
      navigate(to);
    }
  };
  return (
    <a
      href={pathOf(to)}
      className={className}
      aria-current={current}
      tabIndex={tabIndex}
      onClick={onClick}
    >
      {children}
    </a>
  );
}
