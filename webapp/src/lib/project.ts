import { isApiError } from "../api/client";
import type {
  Entry,
  Project,
  ProjectItem,
  ProjectParameter,
  RepositoryFolder,
  RepositoryTree,
} from "../api/types";
import { plural } from "./format";

// The project as a Git source names it; a commit replaces the ref, so it reads what the execution ran.
// A local project is its folder.
export function projectLocation(project: Project, commit?: string): string {
  if (project.kind === "local" || project.uri === undefined) {
    return project.path;
  }
  const sub = project.subPath === undefined || project.subPath === "" ? "" : `//${project.subPath}`;
  return `git::${project.uri}${sub}?ref=${commit ?? project.ref ?? "main"}`;
}

// The card's line: where the project comes from.
export function sourceText(project: Project): string {
  if (project.kind === "local" || project.uri === undefined) {
    return project.path;
  }
  return [project.uri, project.ref, project.subPath]
    .filter((s) => s !== undefined && s !== "")
    .join(" · ");
}

export function filterProjects(
  projects: readonly ProjectItem[],
  query: string,
  tag?: string,
): readonly ProjectItem[] {
  const needle = query.trim().toLowerCase();
  return projects.filter(
    (p) =>
      (tag === undefined || p.tags.includes(tag)) &&
      (p.name.toLowerCase().includes(needle) ||
        (p.description ?? "").toLowerCase().includes(needle)),
  );
}

export function homeHeading(projects: number, running: number): { title: string; line: string } {
  if (projects === 0) {
    return {
      title: "No projects",
      line: "Add a Git project, or put a folder with an index file in Sauron's home.",
    };
  }
  return {
    title: plural(projects, "project", "projects"),
    line:
      running === 0
        ? "Nothing is running. Open a project to run it or to see its history."
        : `${plural(running, "execution", "executions")} running now. Open a project to run it or to see its history.`,
  };
}

// What the configuration says about how many executions are kept and for how long.
export function retention(entries: readonly Entry[]): { records?: number; duration?: string } {
  const value = (key: string): unknown => {
    const entry = entries.find((e) => e.key === `web.execution_cache.${key}`);
    return entry !== undefined && "value" in entry ? entry.value : undefined;
  };
  const records = value("number_of_records");
  const duration = value("maximum_duration");
  return {
    ...(typeof records === "number" ? { records } : {}),
    ...(typeof duration === "string" ? { duration } : {}),
  };
}

// Tags typed as one text, separated by commas, as the API takes them.
export function tagsOf(text: string): string[] {
  return text
    .split(",")
    .map((t) => t.trim().toLowerCase())
    .filter((t) => t !== "");
}

// A folder with an index file is a project; the others are only ways to reach one.
export function projectFolders(tree: RepositoryTree): readonly RepositoryFolder[] {
  return tree.folder.filter((f) => f.index);
}

export const folderLabel = (path: string): string => (path === "" ? "the repository's root" : path);

// The refusals of the API by the field they name, every reason kept; with a prefix, only the fields
// under it, the prefix stripped. No prototype, so a field named like constructor reads as absent.
export function fieldErrorsOf(error: unknown, prefix = ""): Record<string, string[]> {
  const out: Record<string, string[]> = Object.create(null);
  if (isApiError(error)) {
    for (const { field, reason } of error.body.detail ?? []) {
      if (field.startsWith(prefix)) {
        const key = field.slice(prefix.length);
        out[key] = [...(out[key] ?? []), reason];
      }
    }
  }
  return out;
}

// The shared values a save sends: each one edited, trimmed; an emptied one is null, which removes it.
export function valueChanges(
  parameters: readonly ProjectParameter[],
  drafts: Readonly<Record<string, string>>,
): Record<string, string | null> {
  return Object.fromEntries(
    parameters
      .filter((p) => (drafts[p.name] ?? p.value ?? "").trim() !== (p.value ?? ""))
      .map((p) => {
        const draft = (drafts[p.name] ?? "").trim();
        return [p.name, draft === "" ? null : draft];
      }),
  );
}
