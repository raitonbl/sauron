import { afterEach, describe, expect, test } from "bun:test";
import { cleanup, render, screen } from "@testing-library/react";
import { Field } from "./field";

afterEach(cleanup);

describe("TestField", () => {
  test.each<[string, boolean, string | undefined, string[], string]>([
    [
      "required, with a hint",
      true,
      "Shown in the project's history.",
      [],
      "Shown in the project's history.",
    ],
    [
      "a problem is a sentence",
      true,
      undefined,
      ["Give version a value to continue."],
      "Give version a value to continue.",
    ],
    ["plain", false, undefined, [], ""],
  ])("%s", (_, required, hint, errors, described) => {
    // Arrange
    // Act
    render(
      <Field
        label="Name"
        required={required}
        hint={hint}
        errors={errors}
        input={(props) => <input {...props} className="input" />}
      />,
    );
    // Assert
    const input = screen.getByLabelText(/^Name/);
    const ids = (input.getAttribute("aria-describedby") ?? "").split(" ").filter((id) => id !== "");
    expect(ids.map((id) => document.getElementById(id)?.textContent).join(" ")).toBe(described);
    expect(input.getAttribute("aria-invalid")).toBe(errors.length > 0 ? "true" : null);
    expect(document.querySelector(".field-required")?.getAttribute("aria-hidden")).toBe(
      required ? "true" : undefined,
    );
    expect(document.querySelectorAll(".field-errors svg")).toHaveLength(errors.length);
  });
});
