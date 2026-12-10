import type {
  Execution,
  ExecutionState,
  Feature,
  ScenarioCount,
  ScenarioState,
} from "../api/types";
import { isFinished } from "../state/execution";
import { cancellingText, clock, countsText, plural } from "./format";

export type ExecutionAction = "stop" | "retry" | "remove";

// The word a state is shown with: every status but the two the API names differently.
export type StateWord = Exclude<ExecutionState, "COMPLETE" | "STOPPED"> | ScenarioState;

export function stateWord(state: ExecutionState | ScenarioState): StateWord {
  if (state === "COMPLETE") {
    return "PASSED";
  }
  return state === "STOPPED" ? "CANCELLED" : state;
}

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

const sumOf = (count: ScenarioCount, states: Iterable<ScenarioState>): number =>
  [...states].reduce((sum, state) => sum + count[state], 0);

// An execution that errored before it started has no start: its clock runs from its creation.
export function executionElapsed(execution: Execution, now: number): number {
  const end = execution.completionDate === undefined ? now : Date.parse(execution.completionDate);
  return end - Date.parse(execution.startDate ?? execution.creationDate);
}

// The page's title and lead: what the execution is doing, or how it ended.
export function liveHeading(execution: Execution): { title: string; line: string } {
  const count = execution.scenarioCount;
  const total = totalOf(count);
  const progress = `${sumOf(count, COUNTED)} of ${total} finished.`;
  // Skipped and cancelled scenarios ended without a result.
  const ran = count.PASSED + count.FAILED + count.ERRORED;
  switch (execution.state) {
    case "CANCELLING": {
      const waiting = `Waiting for the ${count.RUNNING} running ${count.RUNNING === 1 ? "scenario" : "scenarios"} to stop.`;
      return {
        title: `Stopping ${plural(count.RUNNING, "scenario", "scenarios")}`,
        line:
          count.PENDING === 0
            ? waiting
            : `${waiting} The ${count.PENDING} pending ${count.PENDING === 1 ? "one" : "ones"} will not start.`,
      };
    }
    case "COMPLETE":
      return {
        title:
          count.PASSED === total && total > 1
            ? `All ${total} scenarios passed`
            : `${count.PASSED} of ${plural(total, "scenario", "scenarios")} passed`,
        line: progress,
      };
    case "FAILED":
      return {
        title: `${plural(count.FAILED + count.ERRORED, "scenario", "scenarios")} failed`,
        line: progress,
      };
    case "STOPPED": {
      const after =
        execution.completionDate === undefined
          ? "Stopped."
          : `Stopped after ${clock(executionElapsed(execution, 0), "hms")}.`;
      return {
        title: `Stopped at ${ran} of ${total}`,
        line: `${after} ${plural(total - ran, "scenario", "scenarios")} did not finish.`,
      };
    }
    case "ERRORED":
      return {
        title: "Stopped by an error",
        line: ran === 0 ? "It ended before any scenario finished." : progress,
      };
    default:
      return {
        title: `Watching ${plural(count.RUNNING, "scenario", "scenarios")}`,
        line:
          count.PENDING === 0
            ? progress
            : `${progress} ${count.PENDING} more ${count.PENDING === 1 ? "is" : "are"} pending.`,
      };
  }
}

// What the execution read, as "main at 4f2a9c1"; a local project has neither.
export function sourceText(execution: Execution): string | undefined {
  const commit = execution.commit?.slice(0, 7);
  if (execution.ref === undefined || commit === undefined || execution.ref === execution.commit) {
    return commit ?? execution.ref;
  }
  return `${execution.ref} at ${commit}`;
}

// How much of the project the execution runs, as "All 5 files, 27 scenarios". An execution recorded
// without the two counts tells only its scenarios.
export function selectionText(execution: Execution): string {
  const scenarios = totalOf(execution.scenarioCount);
  const { numberOfFeatures: files, numberOfSelectedScenarios: all } = execution;
  if (files === undefined) {
    return plural(scenarios, "scenario", "scenarios");
  }
  if (execution.scenario.length === 0) {
    return `All ${plural(files, "file", "files")}, ${plural(scenarios, "scenario", "scenarios")}`;
  }
  return all === undefined
    ? `${plural(files, "file", "files")}, ${plural(scenarios, "scenario", "scenarios")}`
    : `${plural(files, "file", "files")}, ${scenarios} of ${plural(all, "scenario", "scenarios")}`;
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
