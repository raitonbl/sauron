import { afterEach, describe, expect, test } from "bun:test";
import { cleanup, render, screen } from "@testing-library/react";
import { Button } from "./button";

afterEach(cleanup);

describe("TestButton", () => {
  test.each<["primary" | "secondary" | "destructive" | undefined, string]>([
    [undefined, "button"],
    ["secondary", "button"],
    ["primary", "button button-primary"],
    ["destructive", "button button-destructive"],
  ])("variant %s has class %s and clicks", (variant, className) => {
    // Arrange
    let clicks = 0;
    render(
      <Button variant={variant} icon="play" onClick={() => clicks++}>
        Run
      </Button>,
    );
    const button = screen.getByRole("button", { name: "Run" });
    // Act
    button.click();
    // Assert
    expect(button.className).toBe(className);
    expect(button.getAttribute("type")).toBe("button");
    expect(clicks).toBe(1);
  });

  test.each<[string]>([["Fix index.yaml to continue"]])("locked says why: %s", (reason) => {
    // Arrange
    let clicks = 0;
    render(
      <Button variant="primary" type="submit" locked={reason} onClick={() => clicks++}>
        Next
      </Button>,
    );
    const button = screen.getByRole("button", { name: "Next" });
    // Act
    button.click();
    // Assert
    expect(clicks).toBe(0);
    expect(button.className).toBe("button button-locked");
    expect(button.getAttribute("aria-disabled")).toBe("true");
    expect(button.getAttribute("type")).toBe("button");
    const described = document.getElementById(button.getAttribute("aria-describedby") ?? "");
    expect(described?.textContent).toBe(reason);
  });
});
