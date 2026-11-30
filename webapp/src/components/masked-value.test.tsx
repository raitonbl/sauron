import { afterEach, describe, expect, test } from "bun:test";
import { cleanup, render, screen } from "@testing-library/react";
import { MaskedValue } from "./masked-value";

afterEach(cleanup);

describe("TestMaskedValue", () => {
  test.each([["renders five asterisks"]])("%s", () => {
    // Arrange
    // Act
    const { container } = render(<MaskedValue />);
    // Assert
    expect(container.textContent).toBe("*****");
    expect(screen.getByLabelText("Hidden value").textContent).toBe("*****");
  });
});
