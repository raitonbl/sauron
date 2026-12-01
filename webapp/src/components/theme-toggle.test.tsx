import { afterEach, beforeEach, describe, expect, test } from "bun:test";
import { act, cleanup, render, screen } from "@testing-library/react";
import { ThemeToggle } from "./theme-toggle";

beforeEach(() => {
  window.localStorage.clear();
  document.documentElement.dataset.theme = "dark";
});

afterEach(() => {
  cleanup();
  delete document.documentElement.dataset.theme;
  window.localStorage.clear();
});

describe("TestThemeToggle", () => {
  test.each<[string, string, string, string]>([
    ["dark to light", "Light mode", "light", "Dark mode"],
  ])("%s", (_, before, theme, after) => {
    // Arrange
    render(<ThemeToggle />);
    const button = screen.getByRole("button", { name: before });
    // Act
    act(() => button.click());
    // Assert
    expect(document.documentElement.dataset.theme).toBe(theme);
    expect(window.localStorage.getItem("sauron.theme")).toBe(theme);
    expect(button.textContent).toBe(after);
  });
});
