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
        { name: "Bump", line: 4, firstLine: 4, lastLine: 5, tags: ["@release"] },
        { name: "Tag", line: 8, firstLine: 7, lastLine: 9, tags: ["@release", "@nightly"] },
      ],
    },
    {
      path: "approvals.feature",
      numberOfScenarios: 1,
      selected: true,
      scenario: [{ name: "Approve", line: 3, firstLine: 3, lastLine: 4 }],
      problem: [{ type: "UNDEFINED-STEP", line: 4, reason: "no sentence matches" }],
    },
    {
      path: "index.yaml",
      numberOfScenarios: 0,
      selected: true,
    },
  ],
};

// What a scenario's Read button downloads: the validation already gave its tags and its lines.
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
    expect(document.body.textContent).toContain("All 3 scenarios selected, in 2 files");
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
      const file = checkbox("Some scenarios of release.feature");
      expect(file.checked).toBe(false);
      expect(file.indeterminate).toBe(true);
      expect(screen.getByRole("button", { name: /^release.feature/ }).textContent).toContain(
        "1 of 2",
      );
      expect(document.body.textContent).toContain("2 of 3 scenarios selected, in 2 files");
    },
  );

  test.each<[string]>([
    ["a selected file's problems stop; deselected, they are a notice that does not"],
  ])("%s", async () => {
    // Arrange
    await renderScope();
    expect(screen.getByRole("region", { name: "Problems" })).toBeDefined();
    expect(document.querySelector(".wizard-status-text")?.textContent).toContain(
      "1 problem in approvals.feature, which is selected. Fix the file or deselect it, then check again.",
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
    expect(document.querySelector(".wizard-status-text")?.textContent).toContain(
      "fetched when this page opened. 2 files, 3 scenarios. Every selected file is valid.",
    );
    expect(screen.queryByRole("button", { name: "Fetch again" })).toBeNull();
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
      await act(async () => screen.getByRole("button", { name: "Read the scenario: Tag" }).click());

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

  test.each<[string]>([
    ["Select all shown ticks only what the filter shows; Select none ticks nothing"],
  ])("%s", async () => {
    // Arrange
    await renderScope();
    fireEvent.click(screen.getByRole("button", { name: "Select none" }));
    fireEvent.click(screen.getByRole("button", { name: "@nightly" }));

    // Act
    fireEvent.click(screen.getByRole("button", { name: "Select all shown" }));

    // Assert
    fireEvent.click(screen.getByRole("button", { name: "@nightly" }));
    expect(document.body.textContent).toContain("1 of 3 scenarios selected, in 1 file");
    fireEvent.click(screen.getByRole("button", { name: "Select none" }));
    expect(document.body.textContent).toContain("No scenario selected");
  });

  test.each<[string]>([
    ["a tag pressed hides rows without deselecting them; Only these N keeps just the ones shown"],
  ])("%s", async () => {
    // Arrange
    await renderScope();
    expect(screen.queryByRole("button", { name: /^Only these/ })).toBeNull();

    // Act
    fireEvent.click(screen.getByRole("button", { name: "@nightly" }));

    // Assert
    expect(document.querySelector(".wizard-files-total")?.textContent).toBe(
      'Showing 1 of 3 scenarios, tagged @nightly. All 3 are still selected. "Only these 1" keeps just the ones shown.',
    );
    fireEvent.click(screen.getByRole("button", { name: "Only these 1" }));
    fireEvent.click(screen.getByRole("button", { name: "@nightly" }));
    expect(document.querySelector(".wizard-files-total")?.textContent).toBe(
      "1 of 3 scenarios selected, in 1 file",
    );
  });

  test.each<[string]>([["Show: Selected keeps only the scenarios ticked"]])("%s", async () => {
    // Arrange
    await renderScope();
    fireEvent.click(checkbox("Every scenario of approvals.feature"));
    fireEvent.click(screen.getByRole("button", { name: /^release.feature/ }));
    fireEvent.click(screen.getByRole("checkbox", { name: /^Bump/ }));
    const show = within(screen.getByRole("group", { name: "Show" }));
    expect(show.getByRole("button", { name: "All" }).getAttribute("aria-pressed")).toBe("true");

    // Act
    fireEvent.click(show.getByRole("button", { name: "Selected" }));

    // Assert
    expect(screen.queryByLabelText("Every scenario of approvals.feature")).toBeNull();
    expect(
      screen
        .getAllByRole("button", { name: /^Read the scenario: / })
        .map((b) => b.getAttribute("aria-label")),
    ).toEqual(["Read the scenario: Tag"]);
    expect(document.querySelector(".wizard-files-total")?.textContent).toBe(
      "Showing 1 of 3 scenarios, selected only.",
    );
  });

  test.each<[string]>([["past two tags, a row names how many more"]])("%s", async () => {
    // Arrange
    const many: Validation = {
      state: "OK",
      feature: [
        {
          path: "release.feature",
          numberOfScenarios: 1,
          selected: true,
          scenario: [{ name: "Bump", line: 4, tags: ["@a", "@b", "@c", "@d"] }],
        },
      ],
    };
    await renderScope({}, many);

    // Act
    fireEvent.click(screen.getByRole("button", { name: /^release.feature/ }));

    // Assert
    expect(screen.getByRole("checkbox", { name: /^Bump/ }).parentElement?.textContent).toBe(
      "Bump@a@b+2 more tags: @c, @d",
    );
  });

  test.each<[string]>([["past twelve files the list is paged, and a search looks in all of them"]])(
    "%s",
    async () => {
      // Arrange
      const files = Array.from({ length: 14 }, (_, i) => ({
        path: `f${String(i + 1).padStart(2, "0")}.feature`,
        numberOfScenarios: 1,
        selected: true,
        scenario: [{ name: `Scenario ${i + 1}`, line: 3 }],
      }));
      await renderScope({}, { state: "OK", feature: files });
      const pages = within(screen.getByRole("navigation", { name: "Pages of files" }));
      expect(pages.getByText("Files 1 to 12 of 14. Search looks in all of them.")).toBeDefined();
      expect(pages.getByRole<HTMLButtonElement>("button", { name: "Previous" }).disabled).toBe(
        true,
      );
      expect(screen.queryByLabelText("Every scenario of f13.feature")).toBeNull();

      // Act
      fireEvent.click(pages.getByRole("button", { name: "Next files" }));

      // Assert
      expect(pages.getByText("Files 13 to 14 of 14. Search looks in all of them.")).toBeDefined();
      expect(screen.queryByLabelText("Every scenario of f01.feature")).toBeNull();
      expect(checkbox("Every scenario of f13.feature").checked).toBe(true);
      expect(pages.getByRole<HTMLButtonElement>("button", { name: "Next files" }).disabled).toBe(
        true,
      );
      fireEvent.change(screen.getByLabelText("Search"), { target: { value: "f01" } });
      expect(checkbox("Every scenario of f01.feature")).toBeDefined();
      expect(screen.queryByRole("navigation", { name: "Pages of files" })).toBeNull();
      expect(document.querySelector(".wizard-files-total")?.textContent).toContain(
        "Showing 1 of 14 scenarios",
      );
    },
  );

  test.each<[string]>([["no row left: said in place of the list"]])("%s", async () => {
    // Arrange
    await renderScope();

    // Act
    fireEvent.change(screen.getByLabelText("Search"), { target: { value: "zzz" } });

    // Assert
    expect(screen.getByText("No scenario matches.")).toBeDefined();
  });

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
