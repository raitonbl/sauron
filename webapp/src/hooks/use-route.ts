import { useCallback, useMemo, useSyncExternalStore } from "react";
import { parseRoute, pathOf, type Route } from "../lib/route";

function subscribe(onChange: () => void): () => void {
  window.addEventListener("popstate", onChange);
  return () => window.removeEventListener("popstate", onChange);
}

const pathname = (): string => window.location.pathname;

export function useRoute(): { route: Route; navigate: (to: Route) => void } {
  const path = useSyncExternalStore(subscribe, pathname);
  const route = useMemo(() => parseRoute(path), [path]);
  const navigate = useCallback((to: Route): void => {
    const next = pathOf(to);
    if (next !== window.location.pathname) {
      window.history.pushState(null, "", next);
      // pushState fires no event; this one tells every useRoute the path changed.
      window.dispatchEvent(new PopStateEvent("popstate"));
    }
    window.scrollTo(0, 0);
  }, []);
  return { route, navigate };
}
