import { afterEach, describe, expect, jest, test } from "bun:test";
import { join } from "node:path";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { arr } from "../api/decode";
import { decodeCollectionParameter, decodeInfo } from "../api/decoders";
import type { CollectionParameter, Info } from "../api/types";
import { initialWizard, type WizardAction, type WizardState } from "../state/wizard";
import { NewExecutionParameters } from "./new-execution-parameters";

const GOLDEN = join(import.meta.dir, "../../../cli/internal/console/web/rest/testdata/golden");

const golden = (name: string): Promise<unknown> => Bun.file(join(GOLDEN, name)).json();

const info: Info = decodeInfo(await golden("info.json"));
const scanned = arr(decodeCollectionParameter)(await golden("collection-parameter-list.json"));

function renderStep(
  parameters: readonly CollectionParameter[],
  overrides: Partial<WizardState> = {},
  dispatch: (action: WizardAction) => void = () => {},
): void {
  const state: WizardState = {
    ...initialWizard(),
    step: "parameters",
    scanned: parameters,
    ...overrides,
  };
  render(<NewExecutionParameters state={state} info={info} dispatch={dispatch} />);
}

function hintOf(input: HTMLElement): string {
  return (input.getAttribute("aria-describedby") ?? "")
    .split(" ")
    .map((id) => document.getElementById(id)?.textContent ?? "")
    .join(" | ");
}

afterEach(cleanup);

const control = (name: string): HTMLInputElement | HTMLSelectElement =>
  screen.getByLabelText<HTMLInputElement | HTMLSelectElement>(new RegExp(`^${name}`));

describe("TestNewExecutionParameters", () => {
  test.each<[string, CollectionParameter[], string, string[]]>([
    [
      "each scanned parameter: a required labelled input",
      scanned,
      "The parameters this collection's scenarios use. All 2 need a value.",
      ["environment", "replicas"],
    ],
    ["none: the step says so", [], "This collection's scenarios use no parameter.", []],
  ])("%s", (_, parameters, lead, names) => {
    // Arrange
    // Act
    renderStep(parameters);
    // Assert
    expect(document.body.textContent).toContain(lead);
    const inputs = names.map(control);
    expect(inputs.map((i) => i.labels?.[0]?.textContent)).toEqual(names.map((n) => `${n} *`));
    expect(inputs.every((i) => i.required)).toBe(true);
  });

  test.each<[string, string, string]>([
    [
      "environment: its description, then its scenarios",
      "environment",
      "Where the release goes. Used in 3 scenarios.",
    ],
    ["replicas: its scenarios", "replicas", "Used in 12 scenarios."],
    [
      "a description with no period: its own sentence still",
      "p",
      "Where it goes. Used in 1 scenario.",
    ],
  ])("%s", (_, name, hint) => {
    // Arrange
    // Act
    renderStep([
      ...scanned,
      { name: "p", numberOfScenarios: 1, schema: { type: "string" }, description: "Where it goes" },
    ]);
    // Assert
    expect(hintOf(control(name))).toBe(hint);
  });

  test.each<[string]>([["a server error sits under its parameter"]])("%s", () => {
    // Arrange
    // Act
    renderStep(scanned, { fieldErrors: { "parameters.replicas": ["needs a value"] } });
    // Assert
    const input = control("replicas");
    expect(input.getAttribute("aria-invalid")).toBe("true");
    expect(hintOf(input)).toBe("Used in 12 scenarios. | needs a value");
    expect(screen.getAllByRole("alert").map((a) => a.textContent)).toEqual(["", "needs a value"]);
  });

  test.each<[string, (input: HTMLElement) => void, WizardAction]>([
    [
      "typing dispatches the value under its name",
      (input) => fireEvent.change(input, { target: { value: "3" } }),
      { type: "parameter", name: "replicas", value: "3" },
    ],
    [
      "leaving the input asks for its check",
      (input) => fireEvent.blur(input),
      { type: "parameter-blur", name: "replicas" },
    ],
  ])("%s", (_, act, want) => {
    // Arrange
    const dispatch = jest.fn((_a: WizardAction) => {});
    renderStep(scanned, {}, dispatch);
    // Act
    act(control("replicas"));
    // Assert
    expect(dispatch).toHaveBeenCalledWith(want);
  });

  test.each<[string]>([["concurrency: bounded by the machine, which the hint names"]])("%s", () => {
    // Arrange
    // Act
    renderStep([]);
    // Assert
    const input = screen.getByRole<HTMLInputElement>("spinbutton", {
      name: "Maximum concurrency",
    });
    expect([input.min, input.max, input.value]).toEqual(["1", "10", "1"]);
    expect(hintOf(input)).toBe(
      "Scenarios that may run at the same time. This machine allows up to 10.",
    );
  });
});
