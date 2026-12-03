import { afterEach, describe, expect, jest, test } from "bun:test";
import { join } from "node:path";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { arr } from "../api/decode";
import { decodeInfo, decodeProject, decodeProjectParameter } from "../api/decoders";
import type { Info, ProjectParameter } from "../api/types";
import { initialWizard, type WizardAction, type WizardState } from "../state/wizard";
import { NewExecutionParameters } from "./new-execution-parameters";

const GOLDEN = join(import.meta.dir, "../../../cli/internal/console/server/rest/testdata/golden");

const golden = (name: string): Promise<unknown> => Bun.file(join(GOLDEN, name)).json();

const info: Info = decodeInfo(await golden("info.json"));
const project = decodeProject(await golden("project.json"));
const scanned = arr(decodeProjectParameter)(await golden("project-parameter-list.json"));

function renderStep(
  parameters: readonly ProjectParameter[],
  overrides: Partial<WizardState> = {},
  dispatch: (action: WizardAction) => void = () => {},
): void {
  const state: WizardState = {
    ...initialWizard("ci"),
    step: "parameters",
    scanned: parameters,
    ...overrides,
  };
  render(
    <NewExecutionParameters project={project} state={state} info={info} dispatch={dispatch} />,
  );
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
  test.each<[string, ProjectParameter[], string, string[]]>([
    [
      "each scanned parameter: a required labelled input",
      scanned,
      "The parameters the scenarios to run use. All 2 need a value.",
      ["environment", "replicas"],
    ],
    ["none: the step says so", [], "The scenarios to run use no parameter.", []],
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
    [
      "a value the values file gives: it says so",
      "q",
      "Used in 1 scenario. Filled in from the values file.",
    ],
  ])("%s", (_, name, hint) => {
    // Arrange
    // Act
    renderStep([
      ...scanned,
      { name: "p", numberOfScenarios: 1, schema: { type: "string" }, description: "Where it goes" },
      { name: "q", numberOfScenarios: 1, schema: { type: "string" }, value: "x" },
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

  test.each<[string, Partial<WizardState>, string]>([
    [
      "a Git project: its ref and the commit the run is pinned at",
      { commit: "0123abcdef0123abcdef" },
      "Set on the project. Fetched when this execution was opened: it runs commit 0123abc, kept with the execution.",
    ],
  ])("%s", (_, overrides, text) => {
    // Arrange
    // Act
    renderStep([], overrides);

    // Assert
    expect(document.body.textContent).toContain(text);
    expect(document.body.textContent).toContain(project.ref ?? "never");
  });

  test.each<[string]>([["a value changed is never saved, and the step says so"]])("%s", () => {
    // Arrange
    // Act
    renderStep(scanned);

    // Assert
    expect(document.body.textContent).toContain(
      "A value changed here is used by this execution only. It is never saved to the project.",
    );
  });
});
