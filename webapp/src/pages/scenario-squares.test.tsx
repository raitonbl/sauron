import { afterEach, describe, expect, test } from "bun:test";
import { cleanup, render, screen } from "@testing-library/react";
import { scenarioList } from "../../tests/live";
import { ScenarioSquares } from "./scenario-squares";

afterEach(cleanup);

describe("TestScenarioSquares", () => {
  test.each<[string]>([["linked squares are out of the tab order, still listed by name"]])(
    "%s",
    async () => {
      // Arrange
      const scenarios = await scenarioList();

      // Act
      render(
        <ScenarioSquares
          scenarios={scenarios}
          label="Scenarios"
          executionId="01M8GP3TQRW088ZJQAN1ZWNZ86"
        />,
      );

      // Assert
      const links = screen.getAllByRole("link");
      expect(links).toHaveLength(scenarios.length);
      expect(links.every((a) => a.getAttribute("tabindex") === "-1")).toBe(true);
      expect(links[0]?.textContent).toBe(`${scenarios[0]?.name}, ${scenarios[0]?.state}`);
    },
  );
});
