import type { Validation, ValidationFeature } from "../api/types";
import { plural } from "../lib/format";

// What a validation says about the files a run reads, and which of them a run is given.
const FEATURE = ".feature";
export const isFeature = (path: string): boolean => path.endsWith(FEATURE);
const isIndex = (path: string): boolean => /^index\.(yaml|json)$/.test(path);
const isValues = (path: string): boolean => /^values\.(yaml|json)$/.test(path);
const isPreset = (path: string): boolean => /^[^/]+\.preset\.(yaml|json)$/.test(path);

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
  if (isPreset(f.path)) {
    return "Preset";
  }
  return isValues(f.path) ? "Shared values" : plural(f.numberOfScenarios, "scenario", "scenarios");
}

const rank = (path: string): number =>
  isIndex(path) ? 0 : isValues(path) ? 1 : isPreset(path) ? 2 : 3;

// The index, then the values, then the presets, then the feature files, each filtered by path,
// any case.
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

export interface EntriesSelection {
  selection: Selection;
  // The entries that name a file or a scenario the validation no longer has.
  dropped: readonly string[];
}

// The inverse of selectionEntries: no entry chooses everything; an entry is split at its first
// ".feature:", as a run splits it.
export function selectionOfEntries(entries: readonly string[], v: Validation): EntriesSelection {
  if (entries.length === 0) {
    return { selection: selectEverything(v), dropped: [] };
  }
  const chosen: Record<string, true | string[]> = {};
  const dropped: string[] = [];
  for (const entry of entries) {
    const at = entry.indexOf(`${FEATURE}:`);
    const path = at < 0 ? entry : entry.slice(0, at + FEATURE.length);
    const name = at < 0 ? undefined : entry.slice(at + FEATURE.length + 1);
    const f = featuresOf(v).find((g) => g.path === path);
    const was = chosen[path];
    if (f === undefined || (name !== undefined && !namesOf(f).includes(name))) {
      dropped.push(entry);
    } else if (name === undefined) {
      chosen[path] = true;
    } else if (was !== true) {
      chosen[path] = [...(was ?? []), name];
    }
  }
  return { selection: reconcile({ ...selectEverything(v, false), ...chosen }, v), dropped };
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
    return (v.feature ?? []).some((f) => isPreset(f.path))
      ? `${filesCount(v)}. The index, the values, the presets and every feature file are valid.`
      : `${filesCount(v)}. The index, the values and every feature file are valid.`;
  }
  return `${plural(problems.length, "problem", "problems")} in ${paths(problems).join(", ")}. Fix ${paths(problems).length === 1 ? "the file" : "the files"}, then fetch again.`;
}

// A scenario as its file's text gives it: its tags, the feature's included, and its lines, from
// its first tag to the line before the next scenario's.
export interface ScenarioBlock {
  name: string;
  tags: readonly string[];
  from: number;
  to: number;
}

const tagsOf = (line: string): string[] =>
  line
    .replace(/\s#.*$/, "")
    .split(/\s+/)
    .filter((t) => t.startsWith("@"));

// The first line of the tags and comments right above line `at` (1-based).
function headOf(lines: readonly string[], at: number): number {
  let from = at;
  while (from > 1 && /^\s*[@#]/.test(lines[from - 2] ?? "")) {
    from--;
  }
  return from;
}

const BOUNDARY = /^\s*(Feature|Rule|Background):/;

// shortcut: a Rule's tags are not inherited; read the Rule lines if a project tags its rules.
export function scenarioBlocks(text: string, f: ValidationFeature): readonly ScenarioBlock[] {
  const lines = text.replace(/\n$/, "").split("\n");
  const feature = lines.findIndex((l) => /^\s*Feature:/.test(l)) + 1;
  const featureTags =
    feature > 0 ? lines.slice(headOf(lines, feature) - 1, feature - 1).flatMap(tagsOf) : [];
  const scenarios = f.scenario ?? [];
  return scenarios.map((s, i) => {
    const from = headOf(lines, s.line);
    const next = scenarios[i + 1];
    let to = next === undefined ? lines.length : headOf(lines, next.line) - 1;
    const boundary = lines.slice(s.line, to).findIndex((l) => BOUNDARY.test(l));
    if (boundary >= 0) {
      to = s.line + boundary;
    }
    while (to > s.line && (lines[to - 1] ?? "").trim() === "") {
      to--;
    }
    const own = lines.slice(from - 1, s.line - 1).flatMap(tagsOf);
    return { name: s.name, tags: [...new Set([...featureTags, ...own])], from, to };
  });
}

export interface ScopeRow {
  file: ValidationFeature;
  // The scenarios shown, by name; every one when the file matched as a whole.
  scenarios: readonly string[];
}

// The feature files and scenarios a search and the tags pressed leave: a scenario shows when its
// name or its file's path holds the search and, when tags are pressed, it carries one of them.
export function scopeRows(
  v: Validation,
  query: string,
  tags: readonly string[],
  blocks: (path: string) => readonly ScenarioBlock[] | undefined,
): readonly ScopeRow[] {
  const needle = query.trim().toLowerCase();
  return featuresOf(v).flatMap((file) => {
    const byPath = file.path.toLowerCase().includes(needle);
    const known = blocks(file.path);
    const scenarios = namesOf(file).filter((name) => {
      const tagged =
        tags.length === 0 ||
        (known?.find((b) => b.name === name)?.tags.some((t) => tags.includes(t)) ?? false);
      return tagged && (byPath || name.toLowerCase().includes(needle));
    });
    const whole = namesOf(file).length === 0 && byPath && tags.length === 0;
    return scenarios.length > 0 || whole ? [{ file, scenarios }] : [];
  });
}
