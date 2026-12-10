import { afterEach, describe, expect, test } from "bun:test";
import { cleanup, render, screen } from "@testing-library/react";
import type { ScenarioCount } from "../api/types";
import { CountChips } from "./count-chips";

const zero: ScenarioCount = {
  PENDING: 0,
  RUNNING: 0,
  PASSED: 0,
  FAILED: 0,
  ERRORED: 0,
  SKIPPED: 0,
  CANCELLED: 0,
};

afterEach(cleanup);

describe("CountChips", () => {
  test.each<[string, Partial<ScenarioCount>, string[]]>([
    [
      "only the states with scenarios, in the counts' order",
      { PASSED: 4, ERRORED: 5, PENDING: 2 },
      ["4 passed", "5 errored", "2 pending"],
    ],
    ["no scenario: an empty list", {}, []],
  ])("%s", (_, counts, want) => {
    // Arrange
    // Act
    render(<CountChips count={{ ...zero, ...counts }} label="Scenarios" />);

    // Assert
    const items = screen.getByRole("list", { name: "Scenarios" }).querySelectorAll("li");
    expect([...items].map((li) => li.textContent)).toEqual(want);
  });
});
