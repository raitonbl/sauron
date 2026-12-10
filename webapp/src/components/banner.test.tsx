import { afterEach, describe, expect, test } from "bun:test";
import { cleanup, render, screen } from "@testing-library/react";
import { Banner } from "./banner";

afterEach(cleanup);

describe("TestBanner", () => {
  test.each<["ok" | "invalid" | "failed" | "success", string, string]>([
    ["ok", "status", "OK"],
    ["invalid", "status", "INVALID"],
    ["failed", "alert", "FAILED"],
    ["success", "status", ""],
  ])("%s is a %s with the word %s", (kind, role, word) => {
    // Arrange
    // Act
    render(<Banner kind={kind}>Preset staging saved.</Banner>);
    // Assert
    const banner = screen.getByRole(role);
    expect(banner.className).toBe(`banner banner-${kind}`);
    expect(banner.textContent).toBe(`${word}Preset staging saved.`);
    expect(banner.querySelector("svg")).not.toBeNull();
    expect(screen.queryByRole("button")).toBeNull();
  });

  test.each<[string]>([["Dismiss"]])("%s calls onDismiss", (name) => {
    // Arrange
    let dismissed = 0;
    render(
      <Banner kind="success" onDismiss={() => dismissed++}>
        Saved.
      </Banner>,
    );
    // Act
    screen.getByRole("button", { name }).click();
    // Assert
    expect(dismissed).toBe(1);
  });
});
