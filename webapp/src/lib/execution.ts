import type {
  Execution,
  ExecutionState,
  Feature,
  ScenarioCount,
  ScenarioState,
} from "../api/types";
import { isFinished } from "../state/execution";
import { cancellingText, countsText, plural } from "./format";

export type ExecutionAction = "stop" | "retry" | "remove";

export function displayName(execution: Execution): string {
  return execution.name === "" ? execution.id : execution.name;
}

// Neither action while CANCELLING: it is already stopping and cannot be removed yet.
export function executionActions(state: ExecutionState): readonly ExecutionAction[] {
  if (state === "STARTING" || state === "RUNNING") {
    return ["stop"];
  }
  return isFinished(state) ? ["retry", "remove"] : [];
}

// What an execution was given to run: every scenario, or the entries it was given.
export function scopeText(execution: Execution): string {
  const entries = execution.scenario.length;
  return entries === 0
    ? "Every scenario"
    : `${plural(entries, "selection", "selections")}: ${execution.scenario.join(", ")}`;
}

export function executionCountsText(execution: Execution): string {
  return execution.state === "CANCELLING"
    ? cancellingText(execution.scenarioCount)
    : countsText(execution.scenarioCount);
}

const COUNTED: ReadonlySet<ScenarioState> = new Set([
  "PASSED",
  "FAILED",
  "ERRORED",
  "SKIPPED",
  "CANCELLED",
]);

export function totalOf(count: ScenarioCount): number {
  return Object.values(count).reduce((sum, n) => sum + n, 0);
}

export function liveHeading(execution: Execution): { title: string; line: string } {
  const count = execution.scenarioCount;
  const finished = [...COUNTED].reduce((sum, state) => sum + count[state], 0);
  const progress = `${finished} of ${totalOf(count)} finished.`;
  return {
    title: isFinished(execution.state)
      ? execution.state
      : `Watching ${plural(count.RUNNING, "scenario", "scenarios")}`,
    line:
      count.PENDING === 0
        ? progress
        : `${progress} ${count.PENDING} more ${count.PENDING === 1 ? "is" : "are"} pending.`,
  };
}

// Every state, zeros included, so no counter appears mid-run and shifts the layout.
export const LIVE_COUNTERS: readonly ScenarioState[] = [
  "RUNNING",
  "PENDING",
  "PASSED",
  "FAILED",
  "ERRORED",
  "SKIPPED",
  "CANCELLED",
];

export function featureName(feature: Feature): string {
  return feature.name ?? feature.path;
}
