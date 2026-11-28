import { describe, expect, test } from "bun:test";
import type { Execution, ExecutionState, ScenarioCount, ScenarioState } from "../api/types";
import {
  displayName,
  type ExecutionAction,
  executionActions,
  executionCountsText,
  homeHeading,
  liveCounters,
  liveHeading,
  totalOf,
} from "./execution";

const NONE: ScenarioCount = {
  WAITING: 0,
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
    href: "/api/v1/execution/01A",
    name: "Release check",
    path: "/features",
    maximumConcurrency: 1,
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
    ["PASSED", ["remove"]],
    ["FAILED", ["remove"]],
    ["ERRORED", ["remove"]],
    ["CANCELLED", ["remove"]],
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
    ["running: counts", "RUNNING", "1 running, 2 waiting, 3 passed"],
    ["cancelling: what happens next", "CANCELLING", "1 still running, 2 will be cancelled"],
  ])("%s", (_, state, expected) => {
    // Arrange
    const e = execution(state, { scenarioCount: { ...NONE, RUNNING: 1, WAITING: 2, PASSED: 3 } });
    // Act
    const got = executionCountsText(e);
    // Assert
    expect(got).toBe(expected);
  });
});

describe("TestHomeHeading", () => {
  test.each<[string, ExecutionState[], string, string]>([
    ["none", [], "No executions running", "Nothing has run yet. Start one with New."],
    ["none running", ["PASSED"], "No executions running", "1 in total. Open one to watch it live."],
    [
      "one",
      ["STARTING", "FAILED"],
      "1 execution running",
      "2 in total. Open one to watch it live.",
    ],
    [
      "cancelling counts as running",
      ["RUNNING", "CANCELLING", "CANCELLED"],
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
        WAITING: 8,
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
      "running with waiting scenarios",
      "RUNNING",
      {
        ...NONE,
        WAITING: 8,
        RUNNING: 3,
        PASSED: 11,
        FAILED: 2,
        ERRORED: 1,
        SKIPPED: 1,
        CANCELLED: 1,
      },
      "Watching 3 scenarios",
      "16 of 27 finished. 8 more are waiting their turn.",
    ],
    [
      "one running, one waiting",
      "RUNNING",
      { ...NONE, WAITING: 1, RUNNING: 1, PASSED: 2 },
      "Watching 1 scenario",
      "2 of 4 finished. 1 more is waiting their turn.",
    ],
    [
      "nothing waiting: second sentence left out",
      "CANCELLING",
      { ...NONE, RUNNING: 2, PASSED: 3 },
      "Watching 2 scenarios",
      "3 of 5 finished.",
    ],
    [
      "finished: the state word",
      "CANCELLED",
      { ...NONE, PASSED: 3, CANCELLED: 2 },
      "CANCELLED",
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

describe("TestLiveCounters", () => {
  test.each<[string, ScenarioCount, ScenarioState[]]>([
    ["the four always", NONE, ["RUNNING", "WAITING", "PASSED", "FAILED"]],
    [
      "the others above zero",
      { ...NONE, ERRORED: 1, CANCELLED: 2 },
      ["RUNNING", "WAITING", "PASSED", "FAILED", "ERRORED", "CANCELLED"],
    ],
  ])("%s", (_, count, expected) => {
    // Arrange
    // Act
    const counters = liveCounters(count);
    // Assert
    expect(counters).toEqual(expected);
  });
});
