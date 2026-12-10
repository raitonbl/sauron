import { afterEach, beforeEach, describe, expect, test } from "bun:test";
import { act, cleanup, render, screen, within } from "@testing-library/react";
import { executionClient, FakeSource, golden, LOADED_AT, source } from "../../tests/live";
import { decodeInfo, decodeScenario } from "../api/decoders";
import type { Info, Scenario } from "../api/types";
import { ScenarioPage } from "./scenario";

const EXECUTION_ID = "01M8GP3TQRW088ZJQAN1ZWNZ86";

const scenario = async (name: string): Promise<Scenario> => decodeScenario(await golden(name));

async function opened(value: Scenario): Promise<void> {
  const info: Info = decodeInfo(await golden("info.json"));
  const client = executionClient({
    getScenario: async () => ({ value, eventId: LOADED_AT }),
  });
  render(
    <ScenarioPage client={client} info={info} executionId={EXECUTION_ID} scenarioId={value.id} />,
  );
  await screen.findByRole("heading", { level: 1, name: value.name });
}

const stepItems = (): HTMLElement[] => [
  ...document.querySelectorAll<HTMLElement>(".scenario-step"),
];

const original = globalThis.EventSource;

beforeEach(() => {
  FakeSource.last = undefined;
  globalThis.EventSource = FakeSource as unknown as typeof EventSource;
});

afterEach(() => {
  cleanup();
  globalThis.EventSource = original;
});

describe("TestScenario", () => {
  test.each<[string]>([["scenario.json"]])("%s", async (name) => {
    // Arrange
    const value = await scenario(name);
    // Act
    await opened(value);
    // Assert
    expect(stepItems().at(-1)?.textContent).toContain("Not started");
    expect(stepItems()[0]?.textContent).toContain("Passed · 00:01");
    expect(stepItems()[3]?.textContent).toContain(
      "Waiting for gitlab: no workflow found yet. Checked 7 times so far.",
    );
    expect(screen.getByText("gitlab-ci")).toBeDefined();
    const mergeRequest = screen.getByRole("link", { name: "!483" });
    expect(mergeRequest.getAttribute("href")).toBe(
      "https://gitlab.example/acme/app/-/merge_requests/483",
    );
    expect(mergeRequest.getAttribute("rel")).toContain("noopener");
    expect(mergeRequest.getAttribute("target")).toBe("_blank");
    expect(screen.getAllByRole("link", { name: /^#9185/ })).toHaveLength(2);
    expect(screen.getByRole("link", { name: "Logs" }).getAttribute("href")).toBe(
      `/execution/${EXECUTION_ID}/scenario/${value.id}/logs`,
    );
    const trail = within(screen.getByRole("navigation", { name: "Breadcrumb" }));
    expect(trail.getAllByRole("link").map((a) => a.textContent)).toEqual([
      "Home",
      "features",
      "Release check",
      "Merge request pipelines",
    ]);
    expect(screen.queryByRole("region", { name: "Error outside the steps" })).toBeNull();
  });

  test.each<[string, Scenario["state"], string, string]>([
    [
      "errored before its first step",
      "ERRORED",
      "before the scenario: gitlab: create branch: 403 Forbidden",
      "The scenario errored before its first step, so none of its steps ran.",
    ],
    [
      "drained: shown as any error",
      "CANCELLED",
      "runner: run drained",
      "The scenario was cancelled before its first step, so none of its steps ran.",
    ],
  ])("an error outside the steps, %s: its own section", async (_, state, error, sentence) => {
    // Arrange
    const value = await scenario("scenario.json");
    const outside: Scenario = {
      ...value,
      state,
      error,
      step: value.step?.map(({ progress: _p, startDate: _s, duration: _d, ...step }) => ({
        ...step,
        state: "SKIPPED",
      })),
    };
    // Act
    await opened(outside);
    // Assert
    const section = screen.getByRole("region", { name: "Error outside the steps" });
    expect(within(section).getByText(sentence)).toBeDefined();
    expect(section.querySelector("pre")?.textContent).toBe(error);
    expect(section.compareDocumentPosition(screen.getByRole("region", { name: "Steps" }))).toBe(
      Node.DOCUMENT_POSITION_FOLLOWING,
    );
  });

  test.each<[string, string]>([
    ["javascript: URL", "javascript:alert(1)"],
    ["relative URL", "/merge_requests/483"],
  ])("merge request with a %s is plain text", async (_, url) => {
    // Arrange
    const value = await scenario("scenario.json");
    const unsafe: Scenario = {
      ...value,
      engine: { ...value.engine, mergeRequest: { id: 483, url } },
    };
    // Act
    await opened(unsafe);
    // Assert
    expect(screen.queryByRole("link", { name: "!483" })).toBeNull();
    expect(screen.getByText("!483")).toBeDefined();
  });

  test.each<[string, (s: Scenario) => Scenario, string | undefined]>([
    [
      "scenario.json: one link to the commit",
      (s) => s,
      "https://gitlab.example/acme/app/-/commit/a17c3e9",
    ],
    [
      "no page: the same text, unlinked",
      (s) => ({ ...s, engine: { ...s.engine, commitUrl: undefined } }),
      undefined,
    ],
  ])("commit: %s", async (_, given, href) => {
    // Arrange
    const value = given(await scenario("scenario.json"));
    const message = value.engine?.commitMessage ?? "";
    // Act
    await opened(value);
    // Assert
    const text = `${message} (a17c3e9)`;
    expect(screen.queryByRole("link", { name: text })?.getAttribute("href")).toBe(href);
    expect(document.querySelector(".scenario-detail-lead [title]")).toBeNull();
    expect(document.querySelector(".scenario-detail-cut")?.textContent).toBe(message);
    expect(document.querySelector(".scenario-detail-lead")?.textContent).toBe(text);
  });

  test.each<[string]>([["ScenarioAttributeValueChangeEvent: the step follows"]])("%s", async () => {
    // Arrange
    await opened(await scenario("scenario.json"));
    const envelope = (await golden("event/ScenarioAttributeValueChangeEvent.json")) as {
      event: { step: Record<string, unknown> };
    };
    const passed = {
      ...envelope,
      event: {
        ...envelope.event,
        step: { ...envelope.event.step, state: "PASSED", duration: 1500 },
      },
    };
    // Act
    act(() => source().emit("ScenarioAttributeValueChangeEvent", passed));
    // Assert
    expect(stepItems()[3]?.textContent).toContain("Passed · 00:01");
  });

  test.each<[string, (f: Scenario) => Scenario, string]>([
    ["scenario-failed.json: expected and got", (f) => f, "expectedSUCCEEDEDgotFAILED"],
    [
      "no expected or got: the error",
      (f) => ({
        ...f,
        step: f.step?.map(({ expected: _e, actual: _a, ...rest }) => rest),
      }),
      "gitlab: job deploy: unexpected status: ended FAILED, expected SUCCEEDED",
    ],
  ])("%s", async (_, given, want) => {
    // Arrange
    const value = given(await scenario("scenario-failed.json"));
    // Act
    await opened(value);
    // Assert
    const failed = document.querySelector(".step-failed .step-body > :last-child");
    expect(failed?.textContent).toBe(want);
    expect(screen.getByText("Step 4 of 6 failed. The last 2 steps were skipped.")).toBeDefined();
  });
});
