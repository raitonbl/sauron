import { afterEach, describe, expect, test } from "bun:test";
import { cleanup, render } from "@testing-library/react";
import { EmptyState } from "./empty-state";

afterEach(cleanup);

describe("TestEmptyState", () => {
  test.each<[string, string]>([["No executions yet", "Run this project to start its first one."]])(
    "%s",
    (title, text) => {
      // Arrange
      // Act
      const { container } = render(
        <EmptyState icon="play" title={title}>
          {text}
        </EmptyState>,
      );
      // Assert
      expect(container.querySelector(".empty-state-title")?.textContent).toBe(title);
      expect(container.querySelector(".empty-state-text")?.textContent).toBe(text);
      expect(container.querySelector("svg")?.getAttribute("aria-hidden")).toBe("true");
      expect(container.querySelector("button, a")).toBeNull();
    },
  );
});
