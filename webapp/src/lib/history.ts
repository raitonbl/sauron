import type { Execution } from "../api/types";
import { isFinished } from "../state/execution";
import { displayName, executionCountsText, scopeText, stateWord, totalOf } from "./execution";
import { plural } from "./format";

const MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];
const DAY = 86_400_000;

const pad = (n: number): string => String(n).padStart(2, "0");
const hourMinute = (d: Date): string => `${pad(d.getHours())}:${pad(d.getMinutes())}`;
const midnight = (d: Date): number =>
  new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime();

// The day and the time where the viewer is: "24 Nov, 10:12".
export function dayTime(iso: string): string {
  const d = new Date(iso);
  return `${d.getDate()} ${MONTHS[d.getMonth()]}, ${hourMinute(d)}`;
}

// When an execution started: today and yesterday by their names, any other day by its date.
export function startedText(iso: string, now: number): string {
  const d = new Date(iso);
  // Rounded, so a day of 23 or 25 hours still counts as one.
  const days = Math.round((midnight(new Date(now)) - midnight(d)) / DAY);
  if (days === 0) {
    return `Today, ${hourMinute(d)}`;
  }
  return days === 1 ? `Yesterday, ${hourMinute(d)}` : dayTime(iso);
}

// The files and scenarios an execution was given. One recorded without its counts says what it can.
export function scopeLine(execution: Execution): string {
  const { numberOfFeatures: files, numberOfSelectedScenarios: all } = execution;
  if (files === undefined || all === undefined) {
    return scopeText(execution);
  }
  const scenarios = plural(all, "scenario", "scenarios");
  if (execution.scenario.length === 0) {
    return `All ${plural(files, "file", "files")}, ${scenarios}`;
  }
  const chosen = totalOf(execution.scenarioCount);
  return `${plural(files, "file", "files")}, ${chosen > 0 && chosen < all ? `${chosen} of ${all} scenarios` : scenarios}`;
}

// What came of an execution: its counts, or why it could not run.
export function resultLine(execution: Execution): string {
  return execution.state === "ERRORED" && execution.error !== undefined
    ? execution.error
    : executionCountsText(execution);
}

// shortcut: "an" only for 8, 11, 18 and 80 to 89, wrong from 800 up; widen if the limit can be that large.
function nth(n: number): string {
  const suffix = n % 100 >= 11 && n % 100 <= 13 ? "th" : (["th", "st", "nd", "rd"][n % 10] ?? "th");
  return `${/^(8\d?|11|18)$/.test(String(n)) ? "an" : "a"} ${n}${suffix}`;
}

// How many finished executions are kept, of how many: one that still runs does not count to the limit.
export function keptText(executions: readonly Execution[], records?: number): string {
  const kept = executions.filter((e) => isFinished(e.state)).length;
  return records === undefined
    ? `${kept} kept.`
    : `${kept} of ${records} kept. When ${nth(records + 1)} finishes, the oldest is removed.`;
}

// By name or by the status word shown.
export function filterExecutions(
  executions: readonly Execution[],
  query: string,
): readonly Execution[] {
  const needle = query.trim().toLowerCase();
  return executions.filter(
    (e) =>
      displayName(e).toLowerCase().includes(needle) ||
      stateWord(e.state).toLowerCase().includes(needle),
  );
}
