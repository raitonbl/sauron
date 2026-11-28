export type Route =
  | { page: "home" }
  | { page: "vocabulary" }
  | { page: "vocabulary-types" }
  | { page: "configuration" }
  | { page: "plugins" }
  | { page: "execution"; executionId: string }
  | { page: "feature"; executionId: string; featureId: string }
  | { page: "scenario" | "logs" | "traces"; executionId: string; scenarioId: string }
  | { page: "not-found" };

const NOT_FOUND: Route = { page: "not-found" };

const STATIC: Readonly<Record<string, Route>> = {
  "": { page: "home" },
  vocabulary: { page: "vocabulary" },
  "vocabulary/types": { page: "vocabulary-types" },
  configuration: { page: "configuration" },
  plugins: { page: "plugins" },
};

function segments(pathname: string): string[] | undefined {
  try {
    return pathname
      .split("/")
      .filter((s) => s !== "")
      .map(decodeURIComponent);
  } catch {
    return undefined;
  }
}

function executionRoute(rest: readonly string[]): Route {
  const [executionId, kind, childId, tail, ...extra] = rest;
  if (executionId === undefined || extra.length > 0) {
    return NOT_FOUND;
  }
  if (kind === undefined) {
    return { page: "execution", executionId };
  }
  if (childId === undefined) {
    return NOT_FOUND;
  }
  if (kind === "feature" && tail === undefined) {
    return { page: "feature", executionId, featureId: childId };
  }
  if (kind !== "scenario") {
    return NOT_FOUND;
  }
  if (tail === undefined) {
    return { page: "scenario", executionId, scenarioId: childId };
  }
  if (tail === "logs" || tail === "traces") {
    return { page: tail, executionId, scenarioId: childId };
  }
  return NOT_FOUND;
}

export function parseRoute(pathname: string): Route {
  const parts = segments(pathname);
  if (parts === undefined) {
    return NOT_FOUND;
  }
  const [first, ...rest] = parts;
  if (first === "execution") {
    return executionRoute(rest);
  }
  return STATIC[parts.join("/")] ?? NOT_FOUND;
}

const at = (...parts: string[]): string => `/${parts.map(encodeURIComponent).join("/")}`;

export function pathOf(route: Route): string {
  switch (route.page) {
    case "home":
    case "not-found":
      return "/";
    case "vocabulary":
      return "/vocabulary";
    case "vocabulary-types":
      return "/vocabulary/types";
    case "configuration":
      return "/configuration";
    case "plugins":
      return "/plugins";
    case "execution":
      return at("execution", route.executionId);
    case "feature":
      return at("execution", route.executionId, "feature", route.featureId);
    case "scenario":
      return at("execution", route.executionId, "scenario", route.scenarioId);
    case "logs":
    case "traces":
      return `${at("execution", route.executionId, "scenario", route.scenarioId)}/${route.page}`;
  }
}
