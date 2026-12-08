import { afterEach, beforeEach, describe, expect, test } from "bun:test";
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { executionClient, FakeSource, listed, scenarioList } from "../../tests/live";
import type { ScenarioSummary } from "../api/types";
import { FeaturePage } from "./feature";

const EXECUTION_ID = "01M8GP3TQRW088ZJQAN1ZWNZ86";
const MERGE_REQUESTS = "01M8GP3VQ0XV756EAVK8JAZM6J";
const TAGGED = "Deploy job waits for approval";

// The fixtures carry seven scenarios for the first feature; this eighth has six tags.
async function scenarios(): Promise<ScenarioSummary[]> {
  const items = await scenarioList();
  const [first] = items;
  if (first === undefined) {
    throw new Error("scenario-list.json is empty");
  }
  const tagged: ScenarioSummary = {
    ...first,
    id: "01M8GP3WQ4DEPLOYAPPROVAL00",
    name: TAGGED,
    tag: ["@gitlab", "@deploy", "@manual", "@approval", "@slow", "@smoke"],
    state: "FAILED",
    stepCount: 6,
    finishedStepCount: 4,
  };
  return [...items, tagged];
}

async function opened(featureId: string): Promise<void> {
  const items = await scenarios();
  const client = executionClient({ listScenarios: async () => listed(items) });
  render(<FeaturePage client={client} executionId={EXECUTION_ID} featureId={featureId} />);
  await screen.findByRole("heading", { level: 1 });
}

const rows = (): HTMLElement[] =>
  within(screen.getByRole("list", { name: "Scenarios" }))
    .queryAllByRole("listitem")
    .filter((row) => row.classList.contains("scenario-row"));

const names = (): string[] => rows().map((row) => row.querySelector("a")?.textContent ?? "");

const row = (name: string): HTMLElement => {
  const found = rows().find((r) => r.querySelector("a")?.textContent === name);
  if (found === undefined) {
    throw new Error(`no row ${name}`);
  }
  return found;
};

const original = globalThis.EventSource;

beforeEach(() => {
  FakeSource.last = undefined;
  globalThis.EventSource = FakeSource as unknown as typeof EventSource;
  window.history.replaceState(null, "", `/execution/${EXECUTION_ID}/feature/${MERGE_REQUESTS}`);
});

afterEach(() => {
  cleanup();
  globalThis.EventSource = original;
});

describe("TestFeature", () => {
  test.each<[string, () => void, () => void]>([
    [
      "every scenario of the feature",
      () => {},
      () => {
        expect(
          screen.getByRole("heading", { level: 1, name: "Merge request pipelines" }),
        ).toBeDefined();
        expect(screen.getByText("merge_request.feature")).toBeDefined();
        expect(rows()).toHaveLength(8);
      },
    ],
    [
      "chip Failed: only failed rows, with its count",
      () => fireEvent.click(screen.getByRole("button", { name: /^Failed/ })),
      () => {
        const chip = screen.getByRole("button", { name: /^Failed/ });
        expect(chip.getAttribute("aria-pressed")).toBe("true");
        expect(chip.textContent).toBe("Failed2");
        expect(names()).toEqual(["A failed job blocks the merge", TAGGED]);
      },
    ],
    [
      "filter @deploy: the rows carrying that tag",
      () =>
        fireEvent.change(screen.getByLabelText("Filter by name or tag"), {
          target: { value: "@DEPLOY" },
        }),
      () => {
        expect(names()).toEqual([TAGGED]);
      },
    ],
    [
      "six tags: four and +2",
      () => {},
      () => {
        const pills = [...row(TAGGED).querySelectorAll(".pill")].map((p) => p.textContent);
        expect(pills).toEqual(["@gitlab", "@deploy", "@manual", "@approval", "+2"]);
        expect(row(TAGGED).textContent).toContain("4 of 6 steps");
      },
    ],
    [
      "a scenario with a preset: the preset's chip; the others none",
      () => {},
      () => {
        const chips = rows().map((r) => r.querySelector(".preset-chip")?.textContent);
        expect(chips.filter((c) => c !== undefined)).toEqual(["preset: staging"]);
        expect(row("A draft merge request starts no pipeline").textContent).toContain(
          "preset: staging",
        );
      },
    ],
    [
      "a running row shows its step bar, a pending row an empty one",
      () => {},
      () => {
        const running = row("New push cancels the old pipeline");
        expect(within(running).getByRole("img", { name: "Step 4 of 5" })).toBeDefined();
        const pending = row("Merge trains run in order");
        expect(pending.textContent).not.toContain("steps");
        expect(within(pending).queryByRole("img")).toBeNull();
        expect(pending.querySelector(".step-bar")).not.toBeNull();
        expect(pending.querySelector(".step-bar-done, .step-bar-current")).toBeNull();
      },
    ],
  ])("%s", async (_, act_, check) => {
    // Arrange
    await opened(MERGE_REQUESTS);
    // Act
    act(act_);
    // Assert
    check();
  });

  test.each<[string]>([
    ["a feature preset: told in the header; a scenario whose own tag names another overrides it"],
  ])("%s", async () => {
    // Arrange
    const items = (await scenarios()).map((s) =>
      s.featureId !== MERGE_REQUESTS
        ? s
        : s.name === TAGGED
          ? {
              ...s,
              tag: ["@sauron_preset_prod", ...(s.tag ?? []), "@sauron_preset_staging"],
              preset: "staging",
            }
          : { ...s, tag: ["@sauron_preset_prod", ...(s.tag ?? [])], preset: "prod" },
    );
    const client = executionClient({ listScenarios: async () => listed(items) });

    // Act
    render(<FeaturePage client={client} executionId={EXECUTION_ID} featureId={MERGE_REQUESTS} />);
    await screen.findByRole("heading", { level: 1 });

    // Assert
    expect(document.querySelector(".feature-preset")?.textContent).toBe(
      "Feature presetpreset: prod@sauron_preset_prod",
    );
    const marked = rows().filter((r) => r.querySelector(".scenario-row-preset") !== null);
    expect(marked.map((r) => r.querySelector(".scenario-row-preset")?.textContent)).toEqual([
      "preset: stagingoverrides prod@sauron_preset_staging",
    ]);
    expect([...row(TAGGED).querySelectorAll(".tags .pill")].map((p) => p.textContent)).toEqual([
      "@gitlab",
      "@deploy",
      "@manual",
      "@approval",
      "+2",
    ]);
  });

  test.each<[string]>([["unknown featureId: not found"]])("%s", async () => {
    // Arrange
    // Act
    await opened("01M8GP3VQ0NOSUCHFEATURE000");
    // Assert
    expect(screen.getByRole("heading", { name: "Page not found" })).toBeDefined();
  });
});
