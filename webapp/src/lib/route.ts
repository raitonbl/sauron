export type Route =
  | { page: "home"; tag?: string }
  | { page: "add-project" }
  | { page: "project"; name: string; tab: ProjectTab }
  // The new execution of a project; from names the finished execution a retry copies.
  | { page: "run"; name: string; from?: string }
  | { page: "vocabulary" }
  | { page: "vocabulary-types" }
  | { page: "configuration" }
  | { page: "plugins" }
  | { page: "execution"; executionId: string }
  | { page: "feature"; executionId: string; featureId: string }
  | { page: "scenario" | "logs" | "traces"; executionId: string; scenarioId: string }
  | { page: "not-found" };

export type ProjectTab = "executions" | "files" | "parameters" | "presets" | "settings";

export const PROJECT_TABS: readonly ProjectTab[] = [
  "executions",
  "files",
  "parameters",
  "presets",
  "settings",
];

const NOT_FOUND: Route = { page: "not-found" };

const STATIC: Readonly<Record<string, Route>> = {
  "": { page: "home" },
  "add-project": { page: "add-project" },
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

function projectRoute(rest: readonly string[]): Route {
  const [name, tab, ...extra] = rest;
  if (name === undefined || extra.length > 0) {
    return NOT_FOUND;
  }
  if (tab === undefined) {
    return { page: "project", name, tab: "executions" };
  }
  if (tab === "run") {
    return { page: "run", name };
  }
  const known = PROJECT_TABS.find((t) => t === tab && t !== "executions");
  return known === undefined ? NOT_FOUND : { page: "project", name, tab: known };
}

// location is a path with its query, as "/?tag=release"; only Home and the new execution read one.
export function parseRoute(location: string): Route {
  const [pathname = "", search = ""] = location.split("?", 2);
  const parts = segments(pathname);
  if (parts === undefined) {
    return NOT_FOUND;
  }
  const [first, ...rest] = parts;
  if (first === "execution") {
    return executionRoute(rest);
  }
  const query = new URLSearchParams(search);
  if (first === "project") {
    const route = projectRoute(rest);
    const from = query.get("from");
    return route.page === "run" && from !== null && from !== "" ? { ...route, from } : route;
  }
  const route = STATIC[parts.join("/")] ?? NOT_FOUND;
  const tag = query.get("tag");
  return route.page === "home" && tag !== null && tag !== "" ? { page: "home", tag } : route;
}

const at = (...parts: string[]): string => `/${parts.map(encodeURIComponent).join("/")}`;

export function pathOf(route: Route): string {
  switch (route.page) {
    case "home":
      return route.tag === undefined ? "/" : `/?${new URLSearchParams({ tag: route.tag })}`;
    case "not-found":
      return "/";
    case "add-project":
      return "/add-project";
    case "project":
      return route.tab === "executions"
        ? at("project", route.name)
        : at("project", route.name, route.tab);
    case "run":
      return route.from === undefined
        ? at("project", route.name, "run")
        : `${at("project", route.name, "run")}?${new URLSearchParams({ from: route.from })}`;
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
