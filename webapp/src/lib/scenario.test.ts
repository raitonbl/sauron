import { describe, expect, test } from "bun:test";
import type { Scenario, ScenarioState, ScenarioSummary, Step } from "../api/types";
import {
  type Detail,
  type FilterChip,
  filterChips,
  filterScenarios,
  type ScenarioFilter,
  scenarioDetails,
  stepPosition,
  stepStatus,
  visibleTags,
} from "./scenario";

function scenario(
  name: string,
  state: ScenarioState,
  overrides: Partial<ScenarioSummary> = {},
): ScenarioSummary {
  return {
    id: name,
    href: `/api/v1/execution/01A/scenario/${name}`,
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
  scenario("Merge trains run in order", "WAITING", { tag: ["@smoke"] }),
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
        { filter: "WAITING", label: "Waiting", count: 1 },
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
        { filter: "WAITING", label: "Waiting", count: 0 },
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
    ["state and query together", "WAITING", "@smoke", ["Merge trains run in order"]],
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
  test.each<[string, Step, string]>([
    ["not started", step({}), "Not started"],
    ["passed", step({ state: "PASSED", duration: 1012 }), "Passed · 00:01"],
    [
      "running ticks from its start",
      step({ state: "RUNNING", startDate: "2026-11-28T09:01:28Z" }),
      "Running · 00:41",
    ],
    ["failed", step({ state: "FAILED", duration: 167_000 }), "Failed · 02:47"],
    ["errored without a duration", step({ state: "ERRORED" }), "Errored"],
    ["skipped", step({ state: "SKIPPED" }), "Skipped"],
    ["cancelled", step({ state: "CANCELLED", duration: 5 }), "Cancelled"],
  ])("%s", (_, given, want) => {
    // Arrange
    // Act
    const got = stepStatus(given, now);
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
        { label: "WORKFLOW", value: "#1", href: "https://ci.example/1" },
        { label: "WORKFLOW", value: "#2" },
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
