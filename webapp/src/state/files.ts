import type { Validation, ValidationFeature } from "../api/types";
import { plural } from "../lib/format";

// What a validation says about the files a run reads, and which of them a run is given.
const FEATURE = ".feature";
export const isFeature = (path: string): boolean => path.endsWith(FEATURE);
const isIndex = (path: string): boolean => /^index\.(yaml|json)$/.test(path);
const isValues = (path: string): boolean => /^values\.(yaml|json)$/.test(path);

const problemsOf = (f: ValidationFeature): number => f.problem?.length ?? 0;
const namesOf = (f: ValidationFeature): readonly string[] => (f.scenario ?? []).map((s) => s.name);

export const featuresOf = (v: Validation): readonly ValidationFeature[] =>
  (v.feature ?? []).filter((f) => isFeature(f.path));

export function filesCount(v: Validation): string {
  const features = featuresOf(v);
  const scenarios = features.reduce((n, f) => n + f.numberOfScenarios, 0);
  return `${plural(features.length, "feature file", "feature files")}, ${plural(scenarios, "scenario", "scenarios")}`;
}

// The text beside a file in a list: its problems, else what it is.
export function fileText(f: ValidationFeature): string {
  const problems = problemsOf(f);
  if (problems > 0) {
    return plural(problems, "problem", "problems");
  }
  if (isIndex(f.path)) {
    return "Project";
  }
  return isValues(f.path) ? "Shared values" : plural(f.numberOfScenarios, "scenario", "scenarios");
}

const rank = (path: string): number => (isIndex(path) ? 0 : isValues(path) ? 1 : 2);

// The index, then the values, then the feature files, each filtered by path, any case.
export function filterFiles(v: Validation, query: string): readonly ValidationFeature[] {
  const needle = query.trim().toLowerCase();
  return (v.feature ?? [])
    .filter((f) => f.path.toLowerCase().includes(needle))
    .map((f, i) => ({ f, i }))
    .sort((a, b) => rank(a.f.path) - rank(b.f.path) || a.i - b.i)
    .map(({ f }) => f);
}

// The file the viewer opens first: the first with a problem, else the first listed.
export function firstFile(v: Validation): string | undefined {
  const files = filterFiles(v, "");
  return (files.find((f) => problemsOf(f) > 0) ?? files[0])?.path;
}

export interface ProblemLine {
  type: string;
  path: string;
  line?: number;
  where: string;
  reason: string;
}

function linesOf(f: ValidationFeature): readonly ProblemLine[] {
  return (f.problem ?? []).map((p) => ({
    type: p.type,
    path: f.path,
    ...(p.line === undefined ? {} : { line: p.line }),
    where: p.line === undefined ? f.path : `${f.path}:${p.line}`,
    reason: p.reason,
  }));
}

export function problemLines(v: Validation): readonly ProblemLine[] {
  return (v.feature ?? []).flatMap(linesOf);
}

// The lines of one file that hold a problem.
export function problemLinesOf(v: Validation, path: string): readonly number[] {
  return problemLines(v).flatMap((p) => (p.path === path && p.line !== undefined ? [p.line] : []));
}

// A feature file's choice: all of it, or the scenarios named (none when empty). A file whose
// scenarios the validation did not name can only be chosen whole.
export type Selection = Readonly<Record<string, true | readonly string[]>>;
export type Check = "all" | "some" | "none";

function normalized(f: ValidationFeature, chosen: readonly string[]): true | readonly string[] {
  const all = namesOf(f);
  return all.length > 0 && all.every((n) => chosen.includes(n)) ? true : chosen;
}

export function selectEverything(v: Validation, on = true): Selection {
  return Object.fromEntries(featuresOf(v).map((f) => [f.path, on ? true : []]));
}

// After a new validation: a choice stays where its file and scenarios still exist, and a file
// not seen before is chosen whole.
export function reconcile(previous: Selection, v: Validation): Selection {
  return Object.fromEntries(
    featuresOf(v).map((f) => {
      const was = previous[f.path];
      const names = namesOf(f);
      return [
        f.path,
        was === undefined || was === true
          ? true
          : normalized(
              f,
              was.filter((n) => names.includes(n)),
            ),
      ];
    }),
  );
}

export function fileCheck(selection: Selection, f: ValidationFeature): Check {
  const chosen = selection[f.path];
  if (chosen === true) {
    return "all";
  }
  return chosen === undefined || chosen.length === 0 ? "none" : "some";
}

export function toggleFile(selection: Selection, f: ValidationFeature): Selection {
  return { ...selection, [f.path]: fileCheck(selection, f) === "all" ? [] : true };
}

export function scenarioChecked(selection: Selection, f: ValidationFeature, name: string): boolean {
  const chosen = selection[f.path];
  return chosen === true || (chosen?.includes(name) ?? false);
}

export function toggleScenario(
  selection: Selection,
  f: ValidationFeature,
  name: string,
): Selection {
  const chosen = selection[f.path];
  const current = chosen === true ? namesOf(f) : (chosen ?? []);
  const next = current.includes(name) ? current.filter((n) => n !== name) : [...current, name];
  return { ...selection, [f.path]: normalized(f, next) };
}

export interface SelectionCount {
  files: number;
  scenarios: number;
}

export function selectedCount(selection: Selection, v: Validation): SelectionCount {
  let files = 0;
  let scenarios = 0;
  for (const f of featuresOf(v)) {
    const chosen = selection[f.path];
    const n = chosen === true ? f.numberOfScenarios : (chosen?.length ?? 0);
    if (fileCheck(selection, f) !== "none") {
      files++;
    }
    scenarios += n;
  }
  return { files, scenarios };
}

export function selectionText(selection: Selection, v: Validation): string {
  const chosen = selectedCount(selection, v);
  const total = featuresOf(v).reduce((n, f) => n + f.numberOfScenarios, 0);
  const files = featuresOf(v).length;
  if (chosen.scenarios === 0) {
    return "Nothing selected";
  }
  return chosen.files === files && chosen.scenarios === total
    ? `All ${plural(files, "file", "files")} and ${plural(total, "scenario", "scenarios")} selected`
    : `${chosen.files} of ${plural(files, "file", "files")}, ${chosen.scenarios} of ${plural(total, "scenario", "scenarios")} selected`;
}

// The `scenario` entries of a request: none when everything is chosen (a run takes every
// scenario); undefined when nothing is.
export function selectionEntries(
  selection: Selection,
  v: Validation,
): readonly string[] | undefined {
  const features = featuresOf(v);
  if (selectedCount(selection, v).scenarios === 0) {
    return undefined;
  }
  if (features.every((f) => selection[f.path] === true)) {
    return [];
  }
  return features.flatMap((f) => {
    const chosen = selection[f.path];
    if (chosen === true) {
      return [f.path];
    }
    return (chosen ?? []).map((name) => `${f.path}:${name}`);
  });
}

export interface ScopeProblems {
  // The index, the values, and the feature files the run reads: they stop it.
  blocking: readonly ProblemLine[];
  // The feature files the run does not read.
  notices: readonly ProblemLine[];
}

export function scopeProblems(v: Validation, selection: Selection): ScopeProblems {
  const blocking: ProblemLine[] = [];
  const notices: ProblemLine[] = [];
  for (const f of v.feature ?? []) {
    const reads = !isFeature(f.path) || fileCheck(selection, f) !== "none";
    (reads ? blocking : notices).push(...linesOf(f));
  }
  return { blocking, notices };
}

const paths = (lines: readonly ProblemLine[]): string[] => [...new Set(lines.map((l) => l.path))];

export function scopeSummary(v: Validation, selection: Selection): string {
  const { blocking } = scopeProblems(v, selection);
  if (blocking.length === 0) {
    return `${filesCount(v)}. Every file the run reads is valid.`;
  }
  const where = paths(blocking);
  const fix = where.some(isFeature) ? "Fix them or deselect the feature files" : "Fix them";
  return `${plural(blocking.length, "problem", "problems")} in ${where.join(", ")}. ${fix}, then check again.`;
}

// For the Files tab, where every file counts: no file can be deselected.
export function filesSummary(v: Validation): string {
  const problems = problemLines(v);
  if (problems.length === 0) {
    return `${filesCount(v)}. The index, the values and every feature file are valid.`;
  }
  return `${plural(problems.length, "problem", "problems")} in ${paths(problems).join(", ")}. Fix ${paths(problems).length === 1 ? "the file" : "the files"}, then fetch again.`;
}
