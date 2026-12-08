import type { Scenario, ScenarioState, ScenarioSummary, Step, StepState } from "../api/types";
import { clock } from "./format";
import { safeHref } from "./href";

export type ScenarioFilter = "ALL" | ScenarioState;

export interface FilterChip {
  filter: ScenarioFilter;
  label: string;
  count: number;
}

const ALWAYS_SHOWN: readonly ScenarioFilter[] = ["ALL", "FAILED", "RUNNING", "PENDING", "PASSED"];
const SHOWN_ABOVE_ZERO: readonly ScenarioState[] = ["ERRORED", "SKIPPED", "CANCELLED"];
const TAGS_SHOWN = 4;

const labelOf = (filter: ScenarioFilter): string =>
  filter.charAt(0) + filter.slice(1).toLowerCase();

const countOf = (scenarios: readonly ScenarioSummary[], filter: ScenarioFilter): number =>
  filter === "ALL" ? scenarios.length : scenarios.filter((s) => s.state === filter).length;

export function filterChips(scenarios: readonly ScenarioSummary[]): readonly FilterChip[] {
  const extra = SHOWN_ABOVE_ZERO.filter((state) => countOf(scenarios, state) > 0);
  return [...ALWAYS_SHOWN, ...extra].map((filter) => ({
    filter,
    label: labelOf(filter),
    count: countOf(scenarios, filter),
  }));
}

export function filterScenarios(
  scenarios: readonly ScenarioSummary[],
  filter: ScenarioFilter,
  query: string,
): readonly ScenarioSummary[] {
  const needle = query.trim().toLowerCase();
  return scenarios.filter(
    (s) =>
      (filter === "ALL" || s.state === filter) &&
      (needle === "" ||
        s.name.toLowerCase().includes(needle) ||
        (s.tag ?? []).some((t) => t.toLowerCase().includes(needle))),
  );
}

export const PRESET_TAG = "@sauron_preset_";

const presetTags = (s: ScenarioSummary): readonly string[] =>
  (s.tag ?? []).filter((t) => t.startsWith(PRESET_TAG));

// The preset a feature's own tag names: a scenario's tags start with its feature's, so it is the
// first preset tag every scenario of the feature carries.
// shortcut: a preset tag every scenario carries on its own, and none on the feature, reads as the
// feature's; the API would have to name the feature's tags to tell them apart.
export function featurePreset(scenarios: readonly ScenarioSummary[]): string | undefined {
  const firsts = new Set(scenarios.map((s) => presetTags(s)[0]));
  const [only] = firsts;
  return firsts.size === 1 && only !== undefined ? only.slice(PRESET_TAG.length) : undefined;
}

export function visibleTags(tags: readonly string[] = []): {
  shown: readonly string[];
  more: number;
} {
  return { shown: tags.slice(0, TAGS_SHOWN), more: Math.max(0, tags.length - TAGS_SHOWN) };
}

// The step being run, counted from 1; without a current step, the one after the last finished.
export function stepPosition(scenario: ScenarioSummary): number {
  const position =
    scenario.currentStep === undefined
      ? scenario.finishedStepCount + 1
      : scenario.currentStep.index + 1;
  return Math.min(position, scenario.stepCount);
}

const STEP_WORDS: Readonly<Record<StepState, string>> = {
  RUNNING: "Running",
  PASSED: "Passed",
  FAILED: "Failed",
  ERRORED: "Errored",
  SKIPPED: "Skipped",
  CANCELLED: "Cancelled",
};

function skippedText(skipped: number): string {
  if (skipped === 0) {
    return "";
  }
  return skipped === 1 ? " The last step was skipped." : ` The last ${skipped} steps were skipped.`;
}

export function stepSummary(scenario: Scenario): string {
  const n = scenario.stepCount;
  switch (scenario.state) {
    case "RUNNING":
      return `Step ${stepPosition(scenario)} of ${n} is running. This page updates as each step finishes.`;
    case "PASSED":
      return n === 1 ? "The step passed." : `All ${n} steps passed.`;
    case "PENDING":
      return "Pending.";
    case "CANCELLED":
      return "Cancelled.";
    case "SKIPPED":
      return "Skipped.";
    case "FAILED":
    case "ERRORED": {
      const steps = scenario.step ?? [];
      const failing = steps.find((s) => s.state === "FAILED" || s.state === "ERRORED");
      if (failing === undefined) {
        return scenario.state === "FAILED"
          ? "Failed outside its steps."
          : "Errored outside its steps.";
      }
      const skipped = steps.filter((s) => s.index > failing.index && s.state === "SKIPPED").length;
      return `Step ${failing.index + 1} of ${n} failed.${skippedText(skipped)}`;
    }
  }
}

export interface StepStatus {
  word: string;
  time?: string;
}

// A running step's clock ticks from its start; a skipped or cancelled one never ran, so no clock.
export function stepStatus(step: Step, now: number): StepStatus {
  if (step.state === undefined || step.state === "PENDING") {
    return { word: "Not started" };
  }
  const word = STEP_WORDS[step.state];
  if (step.state === "SKIPPED" || step.state === "CANCELLED") {
    return { word };
  }
  const took =
    step.duration ??
    (step.state === "RUNNING" && step.startDate !== undefined
      ? now - Date.parse(step.startDate)
      : undefined);
  return took === undefined ? { word } : { word, time: clock(took, "ms") };
}

export type StepMarker = "passed" | "running" | "failed" | "idle";

export function stepMarker(step: Step): StepMarker {
  switch (step.state) {
    case "PASSED":
      return "passed";
    case "RUNNING":
      return "running";
    case "FAILED":
    case "ERRORED":
      return "failed";
    default:
      return "idle";
  }
}

export function stepProgress(step: Step): string | undefined {
  if (step.state !== "RUNNING" || step.progress === undefined) {
    return undefined;
  }
  const { message, attempt } = step.progress;
  return `${message}. Checked ${attempt === 1 ? "once" : `${attempt} times`} so far.`;
}

export interface Detail {
  label: string;
  value: string;
  href?: string;
  // Text drawn before the value, cut at two lines, as a commit's message before its sha.
  lead?: string;
}

function detail(label: string, value: string | undefined, url?: string): Detail[] {
  if (value === undefined || value === "") {
    return [];
  }
  const href = safeHref(url);
  return [href === undefined ? { label, value } : { label, value, href }];
}

export function scenarioDetails(scenario: Scenario, engineName: string): readonly Detail[] {
  const engine = scenario.engine ?? {};
  // A workflow carries only its id, already the value; several are told apart by their number.
  const workflows = engine.workflow ?? [];
  const workflowLabel = (i: number): string =>
    workflows.length > 1 ? `WORKFLOW ${i + 1}` : "WORKFLOW";
  return [
    ...detail("ENGINE", engineName),
    ...detail("GROUP", scenario.executionGroup),
    ...detail("BRANCH", engine.branch),
    ...detail("COMMIT", engine.commit?.slice(0, 7), engine.commitUrl).map((d) =>
      engine.commitMessage ? { ...d, lead: engine.commitMessage } : d,
    ),
    ...(engine.mergeRequest === undefined
      ? []
      : detail("MERGE REQUEST", `!${engine.mergeRequest.id}`, engine.mergeRequest.url)),
    ...workflows.flatMap((w, i) => detail(workflowLabel(i), `#${w.id}`, w.url)),
  ];
}
