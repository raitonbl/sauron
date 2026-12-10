import { describe, expect, test } from "bun:test";
import type { Execution, ExecutionState, ScenarioCount, ScenarioState } from "../api/types";
import {
  displayName,
  type ExecutionAction,
  executionActions,
  executionCountsText,
  executionElapsed,
  liveHeading,
  type StateWord,
  scopeText,
  selectionText,
  sourceText,
  stateWord,
  totalOf,
} from "./execution";

const NONE: ScenarioCount = {
  PENDING: 0,
  RUNNING: 0,
  PASSED: 0,
  FAILED: 0,
  ERRORED: 0,
  SKIPPED: 0,
  CANCELLED: 0,
};

function execution(state: ExecutionState, overrides: Partial<Execution> = {}): Execution {
  return {
    id: "01A",
    name: "Release check",
    path: "/features",
    project: "features",
    scenario: [],
    maximumConcurrency: 1,
    tags: [],
    reportDirectory: "/reports",
    state,
    creationDate: "2026-11-28T09:00:00Z",
    scenarioCount: NONE,
    ...overrides,
  };
}

describe("TestDisplayName", () => {
  test.each<[string, string, string]>([
    ["named", "Release check", "Release check"],
    ["no name: the id", "", "01A"],
  ])("%s", (_, name, expected) => {
    // Arrange
    const e = execution("RUNNING", { name });
    // Act
    const got = displayName(e);
    // Assert
    expect(got).toBe(expected);
  });
});

describe("TestStateWord", () => {
  test.each<[ExecutionState | ScenarioState, StateWord]>([
    ["COMPLETE", "PASSED"],
    ["STOPPED", "CANCELLED"],
    ["STARTING", "STARTING"],
    ["CANCELLING", "CANCELLING"],
    ["FAILED", "FAILED"],
    ["SKIPPED", "SKIPPED"],
  ])("%s is shown as %s", (state, expected) => {
    // Arrange
    // Act
    const got = stateWord(state);
    // Assert
    expect(got).toBe(expected);
  });
});

describe("TestExecutionActions", () => {
  test.each<[ExecutionState, ExecutionAction[]]>([
    ["STARTING", ["stop"]],
    ["RUNNING", ["stop"]],
    ["CANCELLING", []],
    ["COMPLETE", ["retry", "remove"]],
    ["FAILED", ["retry", "remove"]],
    ["ERRORED", ["retry", "remove"]],
    ["STOPPED", ["retry", "remove"]],
  ])("%s", (state, expected) => {
    // Arrange
    // Act
    const got = executionActions(state);
    // Assert
    expect(got).toEqual(expected);
  });
});

describe("TestExecutionCountsText", () => {
  test.each<[string, ExecutionState, string]>([
    ["running: counts", "RUNNING", "1 running, 2 pending, 3 passed"],
    ["cancelling: what happens next", "CANCELLING", "1 still running, 2 will be skipped"],
  ])("%s", (_, state, expected) => {
    // Arrange
    const e = execution(state, { scenarioCount: { ...NONE, RUNNING: 1, PENDING: 2, PASSED: 3 } });
    // Act
    const got = executionCountsText(e);
    // Assert
    expect(got).toBe(expected);
  });
});

describe("TestTotalOf", () => {
  test.each<[string, ScenarioCount, number]>([
    ["none", NONE, 0],
    [
      "every state",
      {
        ...NONE,
        PENDING: 8,
        RUNNING: 3,
        PASSED: 11,
        FAILED: 2,
        ERRORED: 1,
        SKIPPED: 1,
        CANCELLED: 1,
      },
      27,
    ],
  ])("%s", (_, count, expected) => {
    // Arrange
    // Act
    const total = totalOf(count);
    // Assert
    expect(total).toBe(expected);
  });
});

describe("TestLiveHeading", () => {
  test.each<[string, ExecutionState, ScenarioCount, string, string]>([
    [
      "running with pending scenarios",
      "RUNNING",
      {
        ...NONE,
        PENDING: 8,
        RUNNING: 3,
        PASSED: 11,
        FAILED: 2,
        ERRORED: 1,
        SKIPPED: 1,
        CANCELLED: 1,
      },
      "Watching 3 scenarios",
      "16 of 27 finished. 8 more are pending.",
    ],
    [
      "one running, one pending",
      "RUNNING",
      { ...NONE, PENDING: 1, RUNNING: 1, PASSED: 2 },
      "Watching 1 scenario",
      "2 of 4 finished. 1 more is pending.",
    ],
    [
      "nothing pending: second sentence left out",
      "RUNNING",
      { ...NONE, RUNNING: 2, PASSED: 3 },
      "Watching 2 scenarios",
      "3 of 5 finished.",
    ],
    [
      "cancelling: what it waits for and what will not start",
      "CANCELLING",
      { ...NONE, PENDING: 8, RUNNING: 3, PASSED: 14, FAILED: 2 },
      "Stopping 3 scenarios",
      "Waiting for the 3 running scenarios to stop. The 8 pending ones will not start.",
    ],
    [
      "cancelling one, nothing pending",
      "CANCELLING",
      { ...NONE, RUNNING: 1, PASSED: 3 },
      "Stopping 1 scenario",
      "Waiting for the 1 running scenario to stop.",
    ],
    [
      "complete: all passed",
      "COMPLETE",
      { ...NONE, PASSED: 27 },
      "All 27 scenarios passed",
      "27 of 27 finished.",
    ],
    [
      "complete with a skipped scenario: how many passed",
      "COMPLETE",
      { ...NONE, PASSED: 4, SKIPPED: 1 },
      "4 of 5 scenarios passed",
      "5 of 5 finished.",
    ],
    [
      "failed: how many",
      "FAILED",
      { ...NONE, PASSED: 24, FAILED: 2, ERRORED: 1 },
      "3 scenarios failed",
      "27 of 27 finished.",
    ],
    [
      "stopped: where, after how long, and what did not finish",
      "STOPPED",
      { ...NONE, PASSED: 14, FAILED: 2, CANCELLED: 10, SKIPPED: 1 },
      "Stopped at 16 of 27",
      "Stopped after 00:14:32. 11 scenarios did not finish.",
    ],
    [
      "errored before any scenario finished",
      "ERRORED",
      NONE,
      "Stopped by an error",
      "It ended before any scenario finished.",
    ],
    [
      "errored midway: the progress",
      "ERRORED",
      { ...NONE, PASSED: 2, CANCELLED: 3 },
      "Stopped by an error",
      "5 of 5 finished.",
    ],
  ])("%s", (_, state, scenarioCount, title, line) => {
    // Arrange
    const subject = execution(state, {
      scenarioCount,
      startDate: "2026-11-28T09:00:00Z",
      completionDate: "2026-11-28T09:14:32Z",
    });
    // Act
    const heading = liveHeading(subject);
    // Assert
    expect(heading).toEqual({ title, line });
  });
});

describe("TestExecutionElapsed", () => {
  const NOW = Date.parse("2026-11-28T09:10:00Z");
  test.each<[string, Partial<Execution>, number]>([
    ["running: from its start to now", { startDate: "2026-11-28T09:05:00Z" }, 300_000],
    [
      "finished: from its start to its end",
      { startDate: "2026-11-28T09:05:00Z", completionDate: "2026-11-28T09:06:00Z" },
      60_000,
    ],
    ["never started: from its creation", { completionDate: "2026-11-28T09:00:41Z" }, 41_000],
  ])("%s", (_, overrides, expected) => {
    // Arrange
    const e = execution("ERRORED", overrides);
    // Act
    const got = executionElapsed(e, NOW);
    // Assert
    expect(got).toBe(expected);
  });
});

describe("TestSourceText", () => {
  test.each<[string, Partial<Execution>, string | undefined]>([
    ["a ref and its commit", { ref: "main", commit: "4f2a9c1d8e" }, "main at 4f2a9c1"],
    ["a commit as the ref: told once", { ref: "4f2a9c1d8e", commit: "4f2a9c1d8e" }, "4f2a9c1"],
    ["only a commit", { commit: "4f2a9c1d8e" }, "4f2a9c1"],
    ["only a ref", { ref: "main" }, "main"],
    ["a local project: nothing", {}, undefined],
  ])("%s", (_, overrides, expected) => {
    // Arrange
    const e = execution("RUNNING", overrides);
    // Act
    const got = sourceText(e);
    // Assert
    expect(got).toBe(expected);
  });
});

describe("TestSelectionText", () => {
  const count: ScenarioCount = { ...NONE, PASSED: 3 };
  test.each<[string, Partial<Execution>, string]>([
    [
      "every scenario",
      { numberOfFeatures: 5, numberOfSelectedScenarios: 3 },
      "All 5 files, 3 scenarios",
    ],
    [
      "a selection: its part of the files' scenarios",
      { scenario: ["a.feature:It works"], numberOfFeatures: 1, numberOfSelectedScenarios: 9 },
      "1 file, 3 of 9 scenarios",
    ],
    [
      "a selection without the total",
      { scenario: ["a.feature"], numberOfFeatures: 1 },
      "1 file, 3 scenarios",
    ],
    ["recorded without the counts: only its scenarios", {}, "3 scenarios"],
  ])("%s", (_, overrides, expected) => {
    // Arrange
    const e = execution("RUNNING", { scenarioCount: count, ...overrides });
    // Act
    const got = selectionText(e);
    // Assert
    expect(got).toBe(expected);
  });
});

describe("TestScopeText", () => {
  test.each<[string, string[], string]>([
    ["no entry runs every scenario", [], "Every scenario"],
    ["one entry", ["a.feature"], "1 selection: a.feature"],
    ["entries", ["a.feature", "b.feature:It works"], "2 selections: a.feature, b.feature:It works"],
  ])("%s", (_, scenario, expected) => {
    // Arrange
    const e = execution("RUNNING", { scenario });

    // Act
    const got = scopeText(e);

    // Assert
    expect(got).toBe(expected);
  });
});
