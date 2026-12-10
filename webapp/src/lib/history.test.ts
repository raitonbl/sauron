import { describe, expect, test } from "bun:test";
import { golden } from "../../tests/live";
import { arr } from "../api/decode";
import { decodeExecution } from "../api/decoders";
import type { Execution } from "../api/types";
import { dayTime, filterExecutions, keptText, resultLine, scopeLine, startedText } from "./history";

const executions = arr(decodeExecution)(await golden("execution-list.json"));

function named(name: string): Execution {
  const found = executions.find((e) => e.name === name);
  if (found === undefined) {
    throw new Error(`execution-list.json has no ${name}`);
  }
  return found;
}

describe("TestDayTime", () => {
  test.each([
    { local: new Date(2026, 10, 24, 10, 12), want: "24 Nov, 10:12" },
    { local: new Date(2026, 0, 3, 7, 5), want: "3 Jan, 07:05" },
  ])("$want", ({ local, want }) => {
    // Arrange
    const iso = local.toISOString();

    // Act
    const got = dayTime(iso);

    // Assert
    expect(got).toBe(want);
  });
});

describe("TestStartedText", () => {
  const now = new Date(2026, 10, 30, 22, 0).getTime();
  test.each([
    { local: new Date(2026, 10, 30, 21, 41), want: "Today, 21:41" },
    { local: new Date(2026, 10, 30, 0, 0), want: "Today, 00:00" },
    { local: new Date(2026, 10, 29, 23, 59), want: "Yesterday, 23:59" },
    { local: new Date(2026, 10, 28, 2, 0), want: "28 Nov, 02:00" },
  ])("$want", ({ local, want }) => {
    // Arrange
    const iso = local.toISOString();

    // Act
    const got = startedText(iso, now);

    // Assert
    expect(got).toBe(want);
  });
});

describe("TestScopeLine", () => {
  const all = named("Release candidate");
  test.each<{ name: string; execution: Execution; want: string }>([
    { name: "every scenario", execution: all, want: "All 5 files, 27 scenarios" },
    {
      name: "every scenario of the chosen files",
      execution: { ...all, scenario: ["a.feature"], numberOfFeatures: 1 },
      want: "1 file, 27 scenarios",
    },
    {
      name: "some of the scenarios of the chosen files",
      execution: {
        ...all,
        scenario: ["a.feature:3"],
        numberOfFeatures: 1,
        numberOfSelectedScenarios: 40,
      },
      want: "1 file, 27 of 40 scenarios",
    },
    {
      name: "recorded without its counts",
      execution: named("Release 0.0.8"),
      want: "Every scenario",
    },
  ])("$name", ({ execution, want }) => {
    // Arrange (in the row)

    // Act
    const got = scopeLine(execution);

    // Assert
    expect(got).toBe(want);
  });
});

describe("TestResultLine", () => {
  const done = named("Release 0.0.8");
  test.each<{ name: string; execution: Execution; want: string }>([
    { name: "the counts", execution: done, want: "21 passed, 1 skipped" },
    {
      name: "an errored one says why",
      execution: { ...done, state: "ERRORED", error: "The engine did not answer" },
      want: "The engine did not answer",
    },
    {
      name: "an errored one with no reason keeps its counts",
      execution: { ...done, state: "ERRORED" },
      want: "21 passed, 1 skipped",
    },
  ])("$name", ({ execution, want }) => {
    // Arrange (in the row)

    // Act
    const got = resultLine(execution);

    // Assert
    expect(got).toBe(want);
  });
});

describe("TestKeptText", () => {
  test.each<{ name: string; records: number | undefined; want: string }>([
    { name: "the limit unknown", records: undefined, want: "3 kept." },
    {
      name: "a limit of 10",
      records: 10,
      want: "3 of 10 kept. When an 11th finishes, the oldest is removed.",
    },
    {
      name: "a limit of 20",
      records: 20,
      want: "3 of 20 kept. When a 21st finishes, the oldest is removed.",
    },
    {
      name: "a limit of 1",
      records: 1,
      want: "3 of 1 kept. When a 2nd finishes, the oldest is removed.",
    },
    {
      name: "a limit of 7",
      records: 7,
      want: "3 of 7 kept. When an 8th finishes, the oldest is removed.",
    },
    {
      name: "a limit of 111",
      records: 111,
      want: "3 of 111 kept. When a 112th finishes, the oldest is removed.",
    },
  ])("$name: only the finished ones count", ({ records, want }) => {
    // Arrange (in the row)

    // Act
    const got = keptText(executions, records);

    // Assert
    expect(got).toBe(want);
  });
});

describe("TestFilterExecutions", () => {
  test.each<{ name: string; query: string; want: string[] }>([
    { name: "a name", query: "NIGHTLY", want: ["Nightly smoke"] },
    { name: "the status word shown", query: "passed", want: ["Release 0.0.8"] },
    { name: "the API's own word is not one", query: "complete", want: [] },
    { name: "cancelled, not cancelling", query: "cancelled", want: ["Schedule review"] },
    { name: "nothing", query: "nope", want: [] },
  ])("$name", ({ query, want }) => {
    // Arrange (in the row)

    // Act
    const got = filterExecutions(executions, query).map((e) => e.name);

    // Assert
    expect(got).toEqual(want);
  });
});
