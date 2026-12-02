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
        { name: "Bump", line: 4 },
        { name: "Tag", line: 8 },
      ],
    },
    {
      path: "approvals.feature",
      numberOfScenarios: 1,
      selected: true,
      scenario: [{ name: "Approve", line: 3 }],
      problem: [{ type: "UNDEFINED-STEP", line: 4, reason: "no sentence matches" }],
    },
    {
      path: "index.yaml",
      numberOfScenarios: 0,
      selected: true,
    },
  ],
};

// release.feature's tag is every scenario's; Tag adds its own.
const FILES: Record<string, string> = {
  "release.feature":
    "@release\nFeature: Release\n\n  Scenario: Bump\n    Given a\n\n  @nightly\n  Scenario: Tag\n    Given b\n",
  "approvals.feature": "Feature: Approvals\n\n  Scenario: Approve\n    Given a person approves\n",
};

// The page's reducer, so a click changes what the step draws.
function Harness({ initial }: { initial: WizardState }) {
  const [state, setState] = useState(initial);
  const dispatch = (action: WizardAction): void => setState((s) => wizardReducer(s, action));
  return (
    <NewExecutionScope
      client={
        {
          readProjectFile: async (_project: string, path: string) => FILES[path] ?? "",
        } as unknown as ApiClient
      }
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

async function renderScope(
  overrides: Partial<WizardState> = {},
  validated: Validation = validation,
): Promise<void> {
  const opened = wizardReducer(initialWizard("ci"), {
    type: "opened",
    commit: "4f2a9c1e",
    validation: validated,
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
      fireEvent.click(screen.getByRole("button", { name: /^release.feature/ }));

      // Act
      fireEvent.click(screen.getByRole("checkbox", { name: /^Bump/ }));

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

  test.each<[string]>([["a problem in a scenario opens it in place, at the problem's line"]])(
    "%s",
    async () => {
      // Arrange
      await renderScope();

      // Act
      await act(async () =>
        within(screen.getByRole("region", { name: "Problems" }))
          .getByRole("button", { name: /approvals.feature:4/ })
          .click(),
      );

      // Assert
      expect(
        screen
          .getByRole("button", { name: "Read the scenario: Approve" })
          .getAttribute("aria-expanded"),
      ).toBe("true");
      expect(document.body.textContent).toContain("approvals.feature, lines 3 to 4");
      expect(document.activeElement?.id).toBe("line-4");
      expect(
        screen.getByRole("checkbox", { name: /^Approve/ }).parentElement?.textContent,
      ).toContain("1 problem");
    },
  );

  test.each<[string]>([["a problem outside any scenario opens its whole file"]])("%s", async () => {
    // Arrange
    await renderScope(
      {},
      {
        ...validation,
        feature: [
          {
            path: "index.yaml",
            numberOfScenarios: 0,
            selected: true,
            problem: [{ type: "INVALID-INDEX", line: 1, reason: "bad" }],
          },
        ],
      },
    );

    // Act
    await act(async () =>
      within(screen.getByRole("region", { name: "Problems" }))
        .getByRole("button", { name: /index.yaml:1/ })
        .click(),
    );

    // Assert
    expect(await screen.findByRole("region", { name: "Content of index.yaml" })).toBeDefined();
  });

  test.each<[string]>([["reading a scenario shows its lines, its tags included"]])(
    "%s",
    async () => {
      // Arrange
      await renderScope();
      fireEvent.click(screen.getByRole("button", { name: /^release.feature/ }));

      // Act
      fireEvent.click(screen.getByRole("button", { name: "Read the scenario: Tag" }));

      // Assert
      expect(document.body.textContent).toContain("release.feature, lines 7 to 9");
      expect(screen.getByRole("checkbox", { name: /^Tag/ }).parentElement?.textContent).toBe(
        "Tag@release@nightly",
      );
    },
  );

  test.each<[string, string, string[], string[]]>([
    ["a search by scenario name", "tag", [], ["Tag"]],
    ["a search by file shows its every scenario", "release", [], ["Bump", "Tag"]],
    ["a scenario's own tag", "", ["@nightly"], ["Tag"]],
    ["the feature's tag is its scenarios'", "", ["@release"], ["Bump", "Tag"]],
  ])("%s", async (_, query, tags, want) => {
    // Arrange
    await renderScope();

    // Act
    fireEvent.change(screen.getByLabelText("Search"), { target: { value: query } });
    for (const tag of tags) {
      fireEvent.click(screen.getByRole("button", { name: tag }));
    }

    // Assert
    expect(screen.queryByLabelText("Every scenario of approvals.feature")).toBeNull();
    const shown = screen
      .getAllByRole("button", { name: /^Read the scenario: / })
      .map((b) => b.getAttribute("aria-label")?.replace("Read the scenario: ", ""));
    expect(shown).toEqual(want);
  });

  test.each<[string]>([["Select shown ticks only what the filter shows; Clear ticks nothing"]])(
    "%s",
    async () => {
      // Arrange
      await renderScope();
      fireEvent.click(screen.getByRole("button", { name: "Clear" }));
      fireEvent.click(screen.getByRole("button", { name: "@nightly" }));

      // Act
      fireEvent.click(screen.getByRole("button", { name: "Select shown" }));

      // Assert
      expect(document.body.textContent).toContain("1 of 2 files, 1 of 3 scenarios selected");
      fireEvent.click(screen.getByRole("button", { name: "Clear" }));
      expect(document.body.textContent).toContain("Nothing selected");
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
    expect(screen.queryByLabelText("Search")).toBeNull();
  });
});
