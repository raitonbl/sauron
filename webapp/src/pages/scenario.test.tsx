import { afterEach, beforeEach, describe, expect, test } from "bun:test";
import { act, cleanup, render, screen } from "@testing-library/react";
import { executionClient, FakeSource, golden, LOADED_AT, source } from "../../tests/live";
import { decodeInfo, decodeScenario } from "../api/decoders";
import type { Info, Scenario } from "../api/types";
import { ScenarioPage, stepSummary } from "./scenario";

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

describe("TestStepSummary", () => {
  test.each<[string, (s: Scenario, f: Scenario) => Scenario, string]>([
    [
      "scenario.json: running",
      (s) => s,
      "Step 4 of 5 is running. This page updates as each step finishes.",
    ],
    // The fixture fails at its fourth step and skips the two after it.
    ["scenario-failed.json", (_, f) => f, "Step 4 of 6 failed. The last 2 steps were skipped."],
    [
      "failed with one step skipped",
      (_, f) => ({ ...f, step: f.step?.slice(0, 5) }),
      "Step 4 of 6 failed. The last step was skipped.",
    ],
    [
      "all passed",
      (s) => ({ ...s, state: "PASSED", step: s.step?.map((x) => ({ ...x, state: "PASSED" })) }),
      "All 5 steps passed.",
    ],
    [
      "failed with no step failed",
      (_, f) => ({ ...f, step: f.step?.map((x) => ({ ...x, state: "PASSED" })) }),
      "Failed outside its steps.",
    ],
    ["pending", (s) => ({ ...s, state: "PENDING" }), "Pending."],
    ["cancelled", (s) => ({ ...s, state: "CANCELLED" }), "Cancelled."],
    ["skipped", (s) => ({ ...s, state: "SKIPPED" }), "Skipped."],
  ])("%s", async (_, given, want) => {
    // Arrange
    const s = given(await scenario("scenario.json"), await scenario("scenario-failed.json"));
    // Act
    const got = stepSummary(s);
    // Assert
    expect(got).toBe(want);
  });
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
