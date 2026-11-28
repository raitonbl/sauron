import { describe, expect, test } from "bun:test";
import { initialTheme, type Theme } from "./theme";

describe("TestInitialTheme", () => {
  test.each<[string | null, boolean, Theme]>([
    ["light", false, "light"],
    ["dark", true, "dark"],
    [null, true, "light"],
    [null, false, "dark"],
    ["blue", false, "dark"],
  ])("stored %p, prefers light %p → %s", (stored, prefersLight, want) => {
    // Arrange
    // Act
    const got = initialTheme(stored, prefersLight);
    // Assert
    expect(got).toBe(want);
  });
});
