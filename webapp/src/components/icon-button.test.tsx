import { afterEach, describe, expect, test } from "bun:test";
import { cleanup, render, screen } from "@testing-library/react";
import { IconButton } from "./icon-button";

afterEach(cleanup);

describe("TestIconButton", () => {
  test.each<[string, boolean, string]>([
    ["Remove", true, "icon-button icon-button-destructive"],
    ["Read the scenario", false, "icon-button"],
  ])("%s has a spoken label", (label, destructive, className) => {
    // Arrange
    let clicks = 0;
    render(
      <IconButton icon="trash" label={label} destructive={destructive} onClick={() => clicks++} />,
    );
    // Act
    const button = screen.getByRole("button", { name: label });
    button.click();
    // Assert
    expect(button.className).toBe(className);
    expect(button.querySelector("svg")?.getAttribute("aria-hidden")).toBe("true");
    expect(clicks).toBe(1);
  });
});
