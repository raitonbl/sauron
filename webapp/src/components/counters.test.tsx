import { afterEach, describe, expect, test } from "bun:test";
import { cleanup, render } from "@testing-library/react";
import type { ScenarioCount } from "../api/types";
import { Counters } from "./counters";

afterEach(cleanup);

const NONE: ScenarioCount = {
  PENDING: 0,
  RUNNING: 0,
  PASSED: 0,
  FAILED: 0,
  ERRORED: 0,
  SKIPPED: 0,
  CANCELLED: 0,
};

const texts = (selector: string): (string | null)[] =>
  [...document.querySelectorAll(selector)].map((e) => e.textContent);

describe("TestCounters", () => {
  test.each<[string, Partial<ScenarioCount>, string[], string[]]>([
    [
      "counted states large, zeros on the quiet line",
      { RUNNING: 3, PASSED: 14, FAILED: 2 },
      ["RUNNING3", "PASSED14", "FAILED2"],
      ["0 PENDING", "0 ERRORED", "0 SKIPPED", "0 CANCELLED"],
    ],
    [
      "nothing counted: only the quiet line",
      {},
      [],
      ["0 RUNNING", "0 PENDING", "0 PASSED", "0 FAILED", "0 ERRORED", "0 SKIPPED", "0 CANCELLED"],
    ],
    [
      "every state counted: no quiet line",
      { PENDING: 1, RUNNING: 1, PASSED: 1, FAILED: 1, ERRORED: 1, SKIPPED: 1, CANCELLED: 1 },
      ["RUNNING1", "PENDING1", "PASSED1", "FAILED1", "ERRORED1", "SKIPPED1", "CANCELLED1"],
      [],
    ],
  ])("%s", (_, count, counted, zero) => {
    // Arrange
    // Act
    render(<Counters count={{ ...NONE, ...count }} label="Scenario counts" />);
    // Assert
    expect(document.querySelector('section[aria-label="Scenario counts"]')).not.toBeNull();
    expect(texts(".counter")).toEqual(counted);
    expect(texts(".counters-zero li")).toEqual(zero);
    expect(document.querySelectorAll(".counters svg")).toHaveLength(7);
  });
});
