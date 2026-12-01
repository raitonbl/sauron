import { useCallback, useEffect, useMemo, useState, useSyncExternalStore } from "react";
import { parseRoute, pathOf, type Route } from "../lib/route";

function subscribe(onChange: () => void): () => void {
  window.addEventListener("popstate", onChange);
  return () => window.removeEventListener("popstate", onChange);
}

const location = (): string => window.location.pathname + window.location.search;

// Set while a page holds choices the user would lose: in-app navigation asks it first.
let blocker: ((to: Route) => void) | undefined;

function go(to: Route): void {
  const next = pathOf(to);
  if (next !== location()) {
    window.history.pushState(null, "", next);
    // pushState fires no event; this one tells every useRoute the path changed.
    window.dispatchEvent(new PopStateEvent("popstate"));
  }
  window.scrollTo(0, 0);
}

export function useRoute(): { route: Route; navigate: (to: Route) => void } {
  const path = useSyncExternalStore(subscribe, location);
  const route = useMemo(() => parseRoute(path), [path]);
  const navigate = useCallback((to: Route): void => {
    if (blocker === undefined) {
      go(to);
    } else {
      blocker(to);
    }
  }, []);
  return { route, navigate };
}

export interface LeaveGuard {
  // The route a blocked navigation was going to, while the page asks.
  pending?: Route;
  stay: () => void;
  // Leaves to the pending route, or to the one given, without asking.
  leave: (to?: Route) => void;
}

// While active, a reload or a closed tab asks the browser's question, and an in-app navigation
// waits as pending for the page to ask its own.
export function useLeaveGuard(active: boolean): LeaveGuard {
  const [pending, setPending] = useState<Route>();
  useEffect(() => {
    if (!active) {
      return;
    }
    const block = (to: Route): void => setPending(to);
    const onBeforeUnload = (e: BeforeUnloadEvent): void => e.preventDefault();
    blocker = block;
    window.addEventListener("beforeunload", onBeforeUnload);
    return () => {
      if (blocker === block) {
        blocker = undefined;
      }
      window.removeEventListener("beforeunload", onBeforeUnload);
    };
  }, [active]);
  const stay = useCallback(() => setPending(undefined), []);
  const leave = useCallback(
    (to?: Route): void => {
      const target = to ?? pending;
      blocker = undefined;
      setPending(undefined);
      if (target !== undefined) {
        go(target);
      }
    },
    [pending],
  );
  return { pending, stay, leave };
}
