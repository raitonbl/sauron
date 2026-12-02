import { afterEach, describe, expect, test } from "bun:test";
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { useState } from "react";
import { golden } from "../../tests/live";
import type { ApiClient } from "../api/client";
import { decodeProject } from "../api/decoders";
import type { Validation } from "../api/types";
import { initialWizard, type WizardAction, type WizardState, wizardReducer } from "../state/wizard";
import { NewExecutionScope } from "./new-execution-scope";

const project = decodeProject(await golden("project.json"));

const validation: Validation = {
  state: "INVALID",
  feature: [
    {
      path: "release.feature",
      numberOfScenarios: 2,
      selected: true,
      scenario: [
        { name: "Bump", line: 3 },
        { name: "Tag", line: 8 },
      ],
    },
    {
      path: "approvals.feature",
      numberOfScenarios: 1,
      selected: true,
      scenario: [{ name: "Approve", line: 3 }],
      problem: [{ type: "UNDEFINED-STEP", line: 14, reason: "no sentence matches" }],
    },
    {
      path: "index.yaml",
      numberOfScenarios: 0,
      selected: true,
    },
  ],
};

// The page's reducer, so a click changes what the step draws.
function Harness({ initial }: { initial: WizardState }) {
  const [state, setState] = useState(initial);
  const dispatch = (action: WizardAction): void => setState((s) => wizardReducer(s, action));
  return (
    <NewExecutionScope
      client={{ readProjectFile: async () => "Feature: x\n" } as unknown as ApiClient}
      project={project}
      state={state}
      dispatch={dispatch}
      fetchedAt={Date.parse("2026-12-02T10:00:00Z")}
      revision={0}
      onFetch={() => {}}
      onCheck={() => {}}
    />
  );
}

async function renderScope(overrides: Partial<WizardState> = {}): Promise<void> {
  const opened = wizardReducer(initialWizard("ci"), {
    type: "opened",
    commit: "4f2a9c1e",
    validation,
  });
  await act(async () => {
    render(<Harness initial={{ ...opened, ...overrides }} />);
  });
}

afterEach(cleanup);

const checkbox = (name: string): HTMLInputElement => screen.getByLabelText<HTMLInputElement>(name);

describe("TestNewExecutionScope", () => {
  test.each<[string]>([
    ["every feature file is ticked, the index is not in the tree, and the count says all"],
  ])("%s", async () => {
    // Arrange
    // Act
    await renderScope();

    // Assert
    expect(checkbox("Every scenario of release.feature").checked).toBe(true);
    expect(screen.queryByLabelText("Every scenario of index.yaml")).toBeNull();
    expect(document.body.textContent).toContain("All 2 files and 3 scenarios selected");
  });

  test.each<[string]>([["one scenario off: the file is partly ticked and counts its own"]])(
    "%s",
    async () => {
      // Arrange
      await renderScope();
      fireEvent.click(screen.getByLabelText("Scenarios of release.feature"));

      // Act
      fireEvent.click(screen.getByLabelText("Bump"));

      // Assert
      const file = checkbox("Every scenario of release.feature");
      expect(file.checked).toBe(false);
      expect(file.indeterminate).toBe(true);
      expect(screen.getByRole("button", { name: /^release.feature/ }).textContent).toContain(
        "1 of 2",
      );
      expect(document.body.textContent).toContain("2 of 2 files, 2 of 3 scenarios selected");
    },
  );

  test.each<[string]>([
    ["a selected file's problems stop; deselected, they are a notice that does not"],
  ])("%s", async () => {
    // Arrange
    await renderScope();
    expect(screen.getByRole("region", { name: "Problems" })).toBeDefined();
    expect(document.querySelector(".wizard-status-text")?.textContent).toContain(
      "1 problem in approvals.feature. Fix them or deselect the feature files, then check again.",
    );

    // Act
    fireEvent.click(checkbox("Every scenario of approvals.feature"));

    // Assert
    expect(screen.queryByRole("region", { name: "Problems" })).toBeNull();
    expect(
      screen.getByRole("region", {
        name: "1 deselected file with problems, which do not stop this run",
      }),
    ).toBeDefined();
    expect(document.querySelector(".wizard-status-badge")?.textContent).toBe("OK");
  });

  test.each<[string]>([["a problem opens its file at its line"]])("%s", async () => {
    // Arrange
    await renderScope();

    // Act
    await act(async () =>
      within(screen.getByRole("region", { name: "Problems" }))
        .getByRole("button", { name: /approvals.feature:14/ })
        .click(),
    );

    // Assert
    expect(screen.getByRole("button", { name: /approvals.feature/, current: true })).toBeDefined();
  });

  test.each<[string]>([["the filter narrows the tree; None and All set every file"]])(
    "%s",
    async () => {
      // Arrange
      await renderScope();

      // Act
      fireEvent.change(screen.getByLabelText("Filter files"), { target: { value: "rel" } });

      // Assert
      expect(screen.queryByLabelText("Every scenario of approvals.feature")).toBeNull();
      fireEvent.click(screen.getByRole("button", { name: "None" }));
      expect(checkbox("Every scenario of release.feature").checked).toBe(false);
      fireEvent.click(screen.getByRole("button", { name: "All" }));
      expect(checkbox("Every scenario of release.feature").checked).toBe(true);
    },
  );

  test.each<[string]>([["before the project is fetched: told, no tree"]])("%s", async () => {
    // Arrange
    await act(async () => {
      render(<Harness initial={initialWizard("ci")} />);
    });

    // Act
    const status = screen.getByRole("status");

    // Assert
    expect(status.textContent).toBe("Fetching the project…");
    expect(screen.queryByLabelText("Every file")).toBeNull();
  });
});
