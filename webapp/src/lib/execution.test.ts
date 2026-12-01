import { describe, expect, test } from "bun:test";
import type { Execution, ExecutionState, ScenarioCount } from "../api/types";
import {
  displayName,
  type ExecutionAction,
  executionActions,
  executionCountsText,
  homeHeading,
  liveHeading,
  reportStatus,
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
    collection: "features",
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

describe("TestExecutionActions", () => {
  test.each<[ExecutionState, ExecutionAction[]]>([
    ["STARTING", ["stop"]],
    ["RUNNING", ["stop"]],
    ["CANCELLING", []],
    ["COMPLETE", ["remove"]],
    ["FAILED", ["remove"]],
    ["ERRORED", ["remove"]],
    ["STOPPED", ["remove"]],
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

describe("TestHomeHeading", () => {
  test.each<[string, ExecutionState[], string, string]>([
    ["none", [], "No executions running", "Nothing has run yet. Start one with New."],
    [
      "none running",
      ["COMPLETE"],
      "No executions running",
      "1 in total. Open one to watch it live.",
    ],
    [
      "one",
      ["STARTING", "FAILED"],
      "1 execution running",
      "2 in total. Open one to watch it live.",
    ],
    [
      "cancelling counts as running",
      ["RUNNING", "CANCELLING", "STOPPED"],
      "2 executions running",
      "3 in total. Open one to watch it live.",
    ],
  ])("%s", (_, states, title, line) => {
    // Arrange
    const list = states.map((s) => execution(s));
    // Act
    const got = homeHeading(list);
    // Assert
    expect(got).toEqual({ title, line });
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
      "CANCELLING",
      { ...NONE, RUNNING: 2, PASSED: 3 },
      "Watching 2 scenarios",
      "3 of 5 finished.",
    ],
    [
      "finished: the state word",
      "STOPPED",
      { ...NONE, PASSED: 3, CANCELLED: 2 },
      "STOPPED",
      "5 of 5 finished.",
    ],
  ])("%s", (_, state, scenarioCount, title, line) => {
    // Arrange
    const subject = execution(state, { scenarioCount });
    // Act
    const heading = liveHeading(subject);
    // Assert
    expect(heading).toEqual({ title, line });
  });
});

describe("TestReportStatus", () => {
  test.each<[ExecutionState, string]>([
    ["STARTING", "The report is still being written."],
    ["RUNNING", "The report is still being written."],
    ["CANCELLING", "The report is still being written."],
    ["COMPLETE", "The report is complete."],
    ["FAILED", "The report is complete."],
    ["STOPPED", "The report is complete."],
  ])("%s", (state, want) => {
    // Arrange
    // Act
    const got = reportStatus(state);
    // Assert
    expect(got).toBe(want);
  });
});
