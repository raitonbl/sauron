import { describe, expect, test } from "bun:test";
import { golden } from "../../tests/live";
import { decodeScenario } from "../api/decoders";
import type { Scenario, ScenarioState, ScenarioSummary, Step } from "../api/types";
import {
  type Detail,
  type FilterChip,
  filterChips,
  filterScenarios,
  outsideError,
  outsideErrorText,
  type ScenarioFilter,
  type StepMarker,
  type StepStatus,
  scenarioDetails,
  stepMarker,
  stepPosition,
  stepProgress,
  stepStatus,
  stepSummary,
  visibleTags,
} from "./scenario";

const fixture = async (name: string): Promise<Scenario> => decodeScenario(await golden(name));

function scenario(
  name: string,
  state: ScenarioState,
  overrides: Partial<ScenarioSummary> = {},
): ScenarioSummary {
  return {
    id: name,
    featureId: "01F",
    name,
    line: 1,
    state,
    stepCount: 5,
    finishedStepCount: 0,
    ...overrides,
  };
}

const SCENARIOS: readonly ScenarioSummary[] = [
  scenario("A merge request starts a pipeline", "PASSED", { tag: ["@gitlab", "@smoke"] }),
  scenario("A failed job blocks the merge", "FAILED", { tag: ["@gitlab", "@Deploy"] }),
  scenario("New push cancels the old pipeline", "RUNNING"),
  scenario("Merge trains run in order", "PENDING", { tag: ["@smoke"] }),
];

describe("TestFilterChips", () => {
  test.each<[string, readonly ScenarioSummary[], FilterChip[]]>([
    [
      "the five always, with their counts",
      SCENARIOS,
      [
        { filter: "ALL", label: "All", count: 4 },
        { filter: "FAILED", label: "Failed", count: 1 },
        { filter: "RUNNING", label: "Running", count: 1 },
        { filter: "PENDING", label: "Pending", count: 1 },
        { filter: "PASSED", label: "Passed", count: 1 },
      ],
    ],
    [
      "errored and cancelled above zero",
      [scenario("x", "ERRORED"), scenario("y", "CANCELLED")],
      [
        { filter: "ALL", label: "All", count: 2 },
        { filter: "FAILED", label: "Failed", count: 0 },
        { filter: "RUNNING", label: "Running", count: 0 },
        { filter: "PENDING", label: "Pending", count: 0 },
        { filter: "PASSED", label: "Passed", count: 0 },
        { filter: "ERRORED", label: "Errored", count: 1 },
        { filter: "CANCELLED", label: "Cancelled", count: 1 },
      ],
    ],
  ])("%s", (_, scenarios, expected) => {
    // Arrange
    // Act
    const chips = filterChips(scenarios);
    // Assert
    expect(chips).toEqual(expected);
  });
});

describe("TestFilterScenarios", () => {
  test.each<[string, ScenarioFilter, string, string[]]>([
    ["all, no query", "ALL", "", SCENARIOS.map((s) => s.name)],
    ["by state", "FAILED", "", ["A failed job blocks the merge"]],
    [
      "by name, any case",
      "ALL",
      "PIPELINE",
      ["A merge request starts a pipeline", "New push cancels the old pipeline"],
    ],
    ["by tag, any case", "ALL", "@deploy", ["A failed job blocks the merge"]],
    ["state and query together", "PENDING", "@smoke", ["Merge trains run in order"]],
    ["nothing matches", "PASSED", "@deploy", []],
  ])("%s", (_, filter, query, expected) => {
    // Arrange
    // Act
    const rows = filterScenarios(SCENARIOS, filter, query);
    // Assert
    expect(rows.map((s) => s.name)).toEqual(expected);
  });
});

describe("TestVisibleTags", () => {
  test.each<[string, string[] | undefined, string[], number]>([
    ["no tags", undefined, [], 0],
    ["four or fewer: all", ["@a", "@b", "@c", "@d"], ["@a", "@b", "@c", "@d"], 0],
    ["six: four and two more", ["@a", "@b", "@c", "@d", "@e", "@f"], ["@a", "@b", "@c", "@d"], 2],
  ])("%s", (_, tags, shown, more) => {
    // Arrange
    // Act
    const visible = visibleTags(tags);
    // Assert
    expect(visible).toEqual({ shown, more });
  });
});

describe("TestStepPosition", () => {
  test.each<[string, Partial<ScenarioSummary>, number]>([
    [
      "current step index 3: step 4",
      { finishedStepCount: 3, currentStep: { index: 3, keyword: "And", text: "x" } },
      4,
    ],
    ["no current step: after the last finished", { finishedStepCount: 2 }, 3],
    ["never past the last step", { finishedStepCount: 5 }, 5],
  ])("%s", (_, overrides, expected) => {
    // Arrange
    const subject = scenario("x", "RUNNING", overrides);
    // Act
    const position = stepPosition(subject);
    // Assert
    expect(position).toBe(expected);
  });
});

describe("TestStepStatus", () => {
  const now = Date.parse("2026-11-28T09:02:09Z");
  const step = (overrides: Partial<Step>): Step => ({
    index: 0,
    keyword: "Given",
    text: "x",
    ...overrides,
  });
  test.each<[string, Step, StepStatus]>([
    ["not started", step({}), { word: "Not started" }],
    ["passed", step({ state: "PASSED", duration: 1012 }), { word: "Passed", time: "00:01" }],
    [
      "running ticks from its start",
      step({ state: "RUNNING", startDate: "2026-11-28T09:01:28Z" }),
      { word: "Running", time: "00:41" },
    ],
    ["failed", step({ state: "FAILED", duration: 167_000 }), { word: "Failed", time: "02:47" }],
    ["errored without a duration", step({ state: "ERRORED" }), { word: "Errored" }],
    ["skipped", step({ state: "SKIPPED" }), { word: "Skipped" }],
    ["cancelled", step({ state: "CANCELLED", duration: 5 }), { word: "Cancelled" }],
  ])("%s", (_, given, want) => {
    // Arrange
    // Act
    const got = stepStatus(given, now);
    // Assert
    expect(got).toEqual(want);
  });
});

describe("TestStepMarker", () => {
  test.each<[string, Step["state"], StepMarker]>([
    ["passed", "PASSED", "passed"],
    ["running", "RUNNING", "running"],
    ["failed", "FAILED", "failed"],
    ["errored", "ERRORED", "failed"],
    ["skipped", "SKIPPED", "idle"],
    ["cancelled", "CANCELLED", "idle"],
    ["not started", undefined, "idle"],
  ])("%s", (_, state, want) => {
    // Arrange
    const given: Step = { index: 0, keyword: "Given", text: "x", ...(state ? { state } : {}) };
    // Act
    const got = stepMarker(given);
    // Assert
    expect(got).toBe(want);
  });
});

describe("TestStepProgress", () => {
  const running = (attempt?: number): Step => ({
    index: 0,
    keyword: "When",
    text: "x",
    state: "RUNNING",
    ...(attempt === undefined ? {} : { progress: { message: "Waiting for gitlab", attempt } }),
  });
  test.each<[string, Step, string | undefined]>([
    ["seven checks", running(7), "Waiting for gitlab. Checked 7 times so far."],
    ["one check", running(1), "Waiting for gitlab. Checked once so far."],
    ["no progress", running(), undefined],
    ["finished step", { ...running(7), state: "PASSED" }, undefined],
  ])("%s", (_, given, want) => {
    // Arrange
    // Act
    const got = stepProgress(given);
    // Assert
    expect(got).toBe(want);
  });
});

describe("TestScenarioDetails", () => {
  const base = scenario("s", "RUNNING") as Scenario;
  test.each<[string, Scenario, Detail[]]>([
    ["engine only: empty items are not drawn", base, [{ label: "ENGINE", value: "gitlab" }]],
    [
      "every item, unsafe links dropped",
      {
        ...base,
        executionGroup: "gitlab",
        engine: {
          branch: "b",
          commit: "c",
          mergeRequest: { id: 483, url: "javascript:alert(1)" },
          workflow: [{ id: "1", url: "https://ci.example/1" }, { id: "2" }],
        },
      },
      [
        { label: "ENGINE", value: "gitlab" },
        { label: "GROUP", value: "gitlab" },
        { label: "BRANCH", value: "b" },
        { label: "COMMIT", value: "c" },
        { label: "MERGE REQUEST", value: "!483" },
        { label: "WORKFLOW 1", value: "#1", href: "https://ci.example/1" },
        { label: "WORKFLOW 2", value: "#2" },
      ],
    ],
    [
      "a commit with its message and page: one link, the sha cut to 7",
      {
        ...base,
        engine: {
          commit: "a17c3e9d0f",
          commitMessage: "test(sauron): change",
          commitUrl: "https://gitlab.example/c/a17c3e9d0f",
        },
      },
      [
        { label: "ENGINE", value: "gitlab" },
        {
          label: "COMMIT",
          value: "a17c3e9",
          href: "https://gitlab.example/c/a17c3e9d0f",
          lead: "test(sauron): change",
        },
      ],
    ],
    [
      "a commit with an unsafe page: its message, unlinked",
      {
        ...base,
        engine: { commit: "a17c3e9", commitMessage: "m", commitUrl: "javascript:alert(1)" },
      },
      [
        { label: "ENGINE", value: "gitlab" },
        { label: "COMMIT", value: "a17c3e9", lead: "m" },
      ],
    ],
    [
      "one workflow: no number",
      { ...base, engine: { workflow: [{ id: "7" }] } },
      [
        { label: "ENGINE", value: "gitlab" },
        { label: "WORKFLOW", value: "#7" },
      ],
    ],
  ])("%s", (_, given, want) => {
    // Arrange
    // Act
    const got = scenarioDetails(given, "gitlab");
    // Assert
    expect(got).toEqual(want);
  });
});

describe("TestOutsideError", () => {
  const step = (state: Step["state"], error?: string): Step => ({
    index: 0,
    keyword: "Given",
    text: "a project",
    ...(state === undefined ? {} : { state }),
    ...(error === undefined ? {} : { error }),
  });
  test.each<[string, ScenarioState, string | undefined, Step[], string | undefined, string]>([
    [
      "errored before its first step",
      "ERRORED",
      "gitlab: 403 Forbidden",
      [step("SKIPPED")],
      "gitlab: 403 Forbidden",
      "The scenario errored before its first step, so none of its steps ran.",
    ],
    [
      "errored after its steps ran",
      "ERRORED",
      "cleanup: 500",
      [step("PASSED")],
      "cleanup: 500",
      "The scenario errored outside its steps.",
    ],
    [
      "drained: cancelled before it began",
      "CANCELLED",
      "runner: run drained",
      [step(undefined)],
      "runner: run drained",
      "The scenario was cancelled before its first step, so none of its steps ran.",
    ],
    [
      "a step holds the error: none outside",
      "FAILED",
      "step failed",
      [step("FAILED", "step failed")],
      undefined,
      "The scenario failed outside its steps.",
    ],
    [
      "no error",
      "PASSED",
      undefined,
      [step("PASSED")],
      undefined,
      "The scenario errored outside its steps.",
    ],
  ])("%s", (_, state, error, steps, wantError, wantText) => {
    // Arrange
    const s: Scenario = {
      ...scenario("Deploy", state),
      step: steps,
      ...(error === undefined ? {} : { error }),
    };
    // Act
    const got = { error: outsideError(s), text: outsideErrorText(s) };
    // Assert
    expect(got).toEqual({ error: wantError, text: wantText });
  });
});

describe("TestStepSummary", () => {
  test.each<[string, (s: Scenario, f: Scenario) => Scenario, string]>([
    [
      "scenario.json: running",
      (s) => s,
      "Step 4 of 5 is running. This page updates as each step finishes.",
    ],
    // The fixture fails at its fourth step and skips the two after it.
    ["scenario-failed.json", (_, f) => f, "Step 4 of 6 failed. The last 2 steps were skipped."],
    [
      "failed with one step skipped",
      (_, f) => ({ ...f, step: f.step?.slice(0, 5) }),
      "Step 4 of 6 failed. The last step was skipped.",
    ],
    [
      "all passed",
      (s) => ({ ...s, state: "PASSED", step: s.step?.map((x) => ({ ...x, state: "PASSED" })) }),
      "All 5 steps passed.",
    ],
    [
      "failed with no step failed",
      (_, f) => ({ ...f, step: f.step?.map((x) => ({ ...x, state: "PASSED" })) }),
      "Failed outside its steps.",
    ],
    ["pending", (s) => ({ ...s, state: "PENDING" }), "Pending."],
    ["cancelled", (s) => ({ ...s, state: "CANCELLED" }), "Cancelled."],
    ["skipped", (s) => ({ ...s, state: "SKIPPED" }), "Skipped."],
  ])("%s", async (_, given, want) => {
    // Arrange
    const s = given(await fixture("scenario.json"), await fixture("scenario-failed.json"));
    // Act
    const got = stepSummary(s);
    // Assert
    expect(got).toBe(want);
  });
});
