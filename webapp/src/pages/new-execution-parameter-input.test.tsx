import { afterEach, describe, expect, jest, test } from "bun:test";
import { cleanup, fireEvent, render } from "@testing-library/react";
import type { CollectionParameter } from "../api/types";
import { NewExecutionParameterInput } from "./new-execution-parameter-input";

afterEach(cleanup);

const parameter = (
  schema: CollectionParameter["schema"],
  more: Partial<CollectionParameter> = {},
): CollectionParameter => ({ name: "p", numberOfScenarios: 1, schema, ...more });

function renderInput(
  p: CollectionParameter,
  onChange: (value: string) => void = () => {},
): HTMLInputElement | HTMLSelectElement {
  const { container } = render(
    <NewExecutionParameterInput
      parameter={p}
      field={{ id: "p" }}
      value=""
      onChange={onChange}
      onBlur={() => {}}
    />,
  );
  return container.firstElementChild as HTMLInputElement | HTMLSelectElement;
}

describe("TestNewExecutionParameterInput", () => {
  test.each<[string, CollectionParameter, string, Record<string, string | null>, string[][]]>([
    [
      "enum: a select of its values, an empty choice first",
      parameter({ type: "string", enum: ["dev", "prod"] }),
      "SELECT",
      {},
      [
        ["", "Choose a value"],
        ["dev", "dev"],
        ["prod", "prod"],
      ],
    ],
    [
      "enum with a default: no empty choice",
      parameter({ type: "string", enum: ["dev", "prod"] }, { default: "dev" }),
      "SELECT",
      {},
      [
        ["dev", "dev"],
        ["prod", "prod"],
      ],
    ],
    [
      "enum of numbers: written in plain decimal",
      parameter({ type: "number", enum: [1e21, 0.0000001] }),
      "SELECT",
      {},
      [
        ["", "Choose a value"],
        ["1000000000000000000000", "1000000000000000000000"],
        ["0.0000001", "0.0000001"],
      ],
    ],
    [
      "boolean: a yes or no select",
      parameter({ type: "boolean" }),
      "SELECT",
      {},
      [
        ["", "Choose a value"],
        ["true", "yes"],
        ["false", "no"],
      ],
    ],
    [
      "boolean with an enum: still yes or no",
      parameter({ type: "boolean", enum: [true] }, { default: "true" }),
      "SELECT",
      {},
      [["true", "yes"]],
    ],
    [
      "integer: text with a numeric keyboard, no spinner",
      parameter({ type: "integer", minimum: 1, maximum: 5 }, { examples: ["3"] }),
      "INPUT",
      { type: "text", inputmode: "numeric", min: null, max: null, step: null, placeholder: "3" },
      [],
    ],
    [
      "number: text with a decimal keyboard",
      parameter({ type: "number" }),
      "INPUT",
      { type: "text", inputmode: "decimal" },
      [],
    ],
    [
      "string: a text input, its lengths and first example",
      parameter({ type: "string", minLength: 2, maxLength: 8 }, { examples: ["api-12", "x"] }),
      "INPUT",
      { type: "text", inputmode: null, minlength: "2", maxlength: "8", placeholder: "api-12" },
      [],
    ],
  ])("%s", (_, p, tag, attributes, options) => {
    // Arrange
    // Act
    const input = renderInput(p);
    // Assert
    expect(input.tagName).toBe(tag);
    expect(input.required).toBe(true);
    for (const [name, value] of Object.entries(attributes)) {
      expect(input.getAttribute(name)).toBe(value);
    }
    expect([...input.querySelectorAll("option")].map((o) => [o.value, o.textContent])).toEqual(
      options,
    );
  });

  test.each<[string, CollectionParameter, string]>([
    ["integer: unreadable text reaches the check as typed", parameter({ type: "integer" }), "1e3"],
    ["number: a fraction as typed", parameter({ type: "number" }), "0.50"],
  ])("%s", (_, p, typed) => {
    // Arrange
    const onChange = jest.fn((_v: string) => {});
    const input = renderInput(p, onChange);
    // Act
    fireEvent.change(input, { target: { value: typed } });
    // Assert
    expect(onChange).toHaveBeenCalledWith(typed);
  });
});
