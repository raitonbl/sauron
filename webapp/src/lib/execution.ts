import type {
  Execution,
  ExecutionState,
  Feature,
  ScenarioCount,
  ScenarioState,
} from "../api/types";
import { isFinished } from "../state/execution";
import { cancellingText, countsText, plural } from "./format";

export type ExecutionAction = "stop" | "remove";

const ACTIVE: ReadonlySet<ExecutionState> = new Set(["STARTING", "RUNNING", "CANCELLING"]);

export function displayName(execution: Execution): string {
  return execution.name === "" ? execution.id : execution.name;
}

// Neither action while CANCELLING: it is already stopping and cannot be removed yet.
export function executionActions(state: ExecutionState): readonly ExecutionAction[] {
  if (state === "STARTING" || state === "RUNNING") {
    return ["stop"];
  }
  return isFinished(state) ? ["remove"] : [];
}

export function executionCountsText(execution: Execution): string {
  return execution.state === "CANCELLING"
    ? cancellingText(execution.scenarioCount)
    : countsText(execution.scenarioCount);
}

export function homeHeading(executions: readonly Execution[]): { title: string; line: string } {
  const running = executions.filter((e) => ACTIVE.has(e.state)).length;
  return {
    title:
      running === 0
        ? "No executions running"
        : `${plural(running, "execution", "executions")} running`,
    line:
      executions.length === 0
        ? "Nothing has run yet. Start one with New."
        : `${executions.length} in total. Open one to watch it live.`,
  };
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

export function reportStatus(state: ExecutionState): string {
  return isFinished(state) ? "The report is complete." : "The report is still being written.";
}
