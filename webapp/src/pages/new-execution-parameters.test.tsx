import { afterEach, describe, expect, jest, test } from "bun:test";
import { join } from "node:path";
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { ApiError } from "../api/client";
import { arr } from "../api/decode";
import {
  decodeApiErrorBody,
  decodeInfo,
  decodePreset,
  decodeProject,
  decodeProjectParameter,
} from "../api/decoders";
import type { Info, Preset, ProjectParameter } from "../api/types";
import { initialWizard, type WizardAction, type WizardState } from "../state/wizard";
import { NewExecutionParameters } from "./new-execution-parameters";

const GOLDEN = join(import.meta.dir, "../../../cli/internal/console/server/rest/testdata/golden");

const golden = (name: string): Promise<unknown> => Bun.file(join(GOLDEN, name)).json();

const info: Info = decodeInfo(await golden("info.json"));
const project = decodeProject(await golden("project.json"));
const scanned = arr(decodeProjectParameter)(await golden("project-parameter-list.json"));
const presets = arr(decodePreset)(await golden("project-preset-list.json"));
const missing = new ApiError(404, decodeApiErrorBody(await golden("error/NOT_FOUND.json")));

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

const LEAD = "The parameters the project defines.";
const extra: ProjectParameter[] = [
  { name: "p", numberOfScenarios: 1, schema: { type: "string" }, description: "Where it goes" },
  {
    name: "q",
    numberOfScenarios: 1,
    schema: { type: "string" },
    value: "x",
    valueSource: "values",
  },
];

describe("TestNewExecutionParameters", () => {
  test.each<[string, ProjectParameter[], Partial<WizardState>, string, [string, boolean][]]>([
    [
      "each parameter a labelled input, starred only when nothing else gives it a value",
      scanned,
      {},
      `${LEAD} All 2 need a value. Leave a field empty and each scenario keeps the project's value. A value typed in a field overrides it for every scenario.`,
      [
        ["environment", false],
        ["replicas", true],
      ],
    ],
    [
      "with presets: a field left empty keeps each scenario's preset",
      scanned,
      { presets },
      `${LEAD} All 2 need a value. Leave a field empty and each scenario keeps its preset's value, or the project's. A value typed in a field overrides every scenario, presets included.`,
      [
        ["environment", false],
        ["replicas", true],
      ],
    ],
    [
      "one parameter nothing fills: it needs a value",
      scanned.slice(1),
      {},
      `${LEAD} It needs a value.`,
      [["replicas", true]],
    ],
    ["none: the step says so", [], {}, "The scenarios to run use no parameter.", []],
  ])("%s", (_, parameters, overrides, lead, fields) => {
    // Arrange
    // Act
    renderStep(parameters, overrides);
    // Assert
    expect(screen.getByRole("region", { name: "Parameters" }).querySelector("p")?.textContent).toBe(
      lead,
    );
    const inputs = fields.map(([name]) => control(name));
    expect(inputs.map((i) => [i.labels?.[0]?.textContent, i.required])).toEqual(
      fields.map(([name, required]) => [required ? `${name} *` : name, required]),
    );
  });

  test.each<[string, string, Partial<WizardState>, string, [string, string][], boolean]>([
    [
      "a default: what it is, then the value each scenario takes",
      "environment",
      {},
      "Where the release goes. Used in 3 scenarios. | Empty: each scenario uses its value below.",
      [["Project", "dev the default in index.yaml"]],
      false,
    ],
    [
      "presets: each preset's value, then the project's",
      "environment",
      { presets },
      "Where the release goes. Used in 3 scenarios. | Empty: each scenario uses its value below.",
      [
        ["production", "prod"],
        ["staging", "staging"],
        ["Project", "dev the default in index.yaml"],
      ],
      false,
    ],
    [
      "a value typed: it overrides them all, and the row is marked",
      "environment",
      { presets, parameters: { environment: "staging" } },
      "Where the release goes. Used in 3 scenarios. | Overrides every scenario. The values below are not used.",
      [
        ["production", "prod"],
        ["staging", "staging"],
        ["Project", "dev the default in index.yaml"],
      ],
      true,
    ],
    [
      "nothing gives it a value, presets in the selection: typed for every scenario",
      "replicas",
      { presets, parameters: { replicas: "3" } },
      "Used in 12 scenarios. | No preset or shared value sets it. Typed for this execution, for every scenario.",
      [],
      false,
    ],
    [
      "nothing gives it a value, no preset: typed for this execution",
      "replicas",
      { parameters: { replicas: "3" } },
      "Used in 12 scenarios. | No shared value. Typed for this execution.",
      [],
      false,
    ],
    [
      "a description with no period: its own sentence still",
      "p",
      { parameters: { p: "eu" } },
      "Where it goes. Used in 1 scenario. | No shared value. Typed for this execution.",
      [],
      false,
    ],
    [
      "a shared value: the project's, and where it comes from",
      "q",
      {},
      "Used in 1 scenario. | Empty: each scenario uses its value below.",
      [["Project", "x from values.yaml"]],
      false,
    ],
  ])("%s", (_, name, overrides, hint, sources, overriding) => {
    // Arrange
    // Act
    renderStep([...scanned, ...extra], overrides);
    // Assert
    const input = control(name);
    const [aboutId, hintId, sourcesId] = (input.getAttribute("aria-describedby") ?? "").split(" ");
    expect(
      [aboutId, hintId].map((id) => document.getElementById(id ?? "")?.textContent).join(" | "),
    ).toBe(hint);
    const details = document.getElementById(sourcesId ?? "");
    expect(
      details === null
        ? []
        : within(details)
            .getAllByRole("term")
            .map((dt) => [dt.textContent, dt.nextElementSibling?.textContent]),
    ).toEqual(sources);
    const empty = input.getAttribute("placeholder") ?? input.querySelector("option")?.textContent;
    expect(empty ?? undefined).toBe(
      sources.length === 0 ? undefined : "Override for every scenario",
    );
    expect(input.closest(".params-field-overriding") !== null).toBe(overriding);
  });

  test.each<[string]>([["a parameter nothing fills is told at once, in place of its hint"]])(
    "%s",
    () => {
      // Arrange
      // Act
      renderStep(scanned, { presets });
      // Assert
      const input = control("replicas");
      expect(input.getAttribute("aria-invalid")).toBe("true");
      expect(hintOf(input)).toBe(
        "Used in 12 scenarios. | Give replicas a value to continue. No shared value sets it.",
      );
      expect(control("environment").getAttribute("aria-invalid")).toBeNull();
    },
  );

  test.each<[string]>([["a server error sits under its parameter"]])("%s", () => {
    // Arrange
    // Act
    renderStep(scanned, {
      parameters: { replicas: "9" },
      fieldErrors: { "parameters.replicas": ["greater than 5"] },
    });
    // Assert
    const input = control("replicas");
    expect(input.getAttribute("aria-invalid")).toBe("true");
    expect(hintOf(input)).toBe(
      "Used in 12 scenarios. | No shared value. Typed for this execution. | greater than 5",
    );
    expect(screen.getAllByRole("alert").map((a) => a.textContent)).toEqual(["", "greater than 5"]);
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

  test.each<[string, Partial<WizardState>, string]>([
    [
      "a value changed is never saved, and the step says so",
      {},
      "A value changed here is used by this execution only. It is never saved to the project.",
    ],
    [
      "with presets: nor to a preset",
      { presets },
      "A value typed here is used by this execution only. It is never saved to the project or to a preset.",
    ],
  ])("%s", (_, overrides, text) => {
    // Arrange
    // Act
    renderStep(scanned, overrides);

    // Assert
    expect(document.querySelector(".params-card-foot")?.textContent).toBe(text);
  });

  test.each<[string, Preset[], string[]]>([
    [
      "presets: the selected scenarios by preset, each with its count and file",
      presets,
      ["production", "8 scenarios", "production.preset.json", "staging", "14 scenarios"],
    ],
  ])("%s", (_, items, texts) => {
    // Arrange
    // Act
    renderStep(scanned, { presets: items });

    // Assert
    const section = screen.getByRole("region", { name: "Presets" });
    for (const text of texts) {
      expect(section.textContent).toContain(text);
    }
  });

  test.each<[string, number, string, string]>([
    [
      "the server's count: the lead and the scenarios no preset names",
      27,
      "27 selected scenarios",
      "5 scenarios",
    ],
  ])("%s", (_, count, lead, none) => {
    // Arrange
    // Act
    renderStep(scanned, { presets, presetScenarioCount: count });

    // Assert
    const section = screen.getByRole("region", { name: "Presets" });
    expect(section.querySelector(".params-card-lead")?.textContent).toContain(lead);
    expect(section.querySelector(".preset-card-none .preset-card-count")?.textContent).toBe(none);
  });

  test.each<[string]>([["no preset: the step has no Presets section"]])("%s", () => {
    // Arrange
    // Act
    renderStep(scanned, { presets: [] });

    // Assert
    expect(screen.queryByRole("region", { name: "Presets" })).toBeNull();
  });

  test.each<[string, Partial<WizardState>, string]>([
    ["presets not read yet: the section says so", {}, "Loading the presets…"],
    [
      "presets refused: the section gives the reason, and the step still shows",
      { presetsError: missing },
      "no execution has this id",
    ],
  ])("%s", (_, overrides, text) => {
    // Arrange
    // Act
    renderStep(scanned, overrides);

    // Assert
    const section = screen.getByRole("region", { name: "Presets" });
    expect(within(section).getByRole("status").textContent).toContain(text);
    expect(screen.getByRole("region", { name: "Parameters" })).toBeDefined();
  });

  test.each<[string, string, [string, string][]]>([
    [
      "the preset's dialog: its values, and the parameters it leaves to the project",
      "staging",
      [
        ["environment", "staging"],
        ["repositoryUrl", "https://nexus.example/repo"],
        ["replicas", "Not set by this preset"],
      ],
    ],
  ])("%s", (_, name, rows) => {
    // Arrange
    renderStep(scanned, { presets });

    // Act
    fireEvent.click(screen.getByRole("button", { name: `See what the preset ${name} sets` }));

    // Assert
    const dialog = screen.getByRole("dialog", { name: `Preset ${name}` });
    const shown = within(dialog)
      .getAllByRole("term")
      .map((dt) => [dt.textContent, dt.nextElementSibling?.textContent]);
    expect(shown).toEqual(rows);
    expect(dialog.textContent).toContain("Read only.");
  });
});
