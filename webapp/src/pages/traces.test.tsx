import { afterEach, beforeEach, describe, expect, test } from "bun:test";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { executionClient, FakeSource, golden, LOADED_AT } from "../../tests/live";
import type { ApiClient } from "../api/client";
import { decodeScenario, decodeTrace } from "../api/decoders";
import type { Trace } from "../api/types";
import { TracesPage } from "./traces";

const EXECUTION_ID = "01M8GP3TQRW088ZJQAN1ZWNZ86";

async function opened(getTrace: ApiClient["getTrace"]): Promise<void> {
  const scenario = decodeScenario(await golden("scenario.json"));
  const client = executionClient({
    getScenario: async () => ({ value: scenario, eventId: LOADED_AT }),
    getTrace,
  });
  render(<TracesPage client={client} executionId={EXECUTION_ID} scenarioId={scenario.id} />);
  await screen.findByRole("heading", { level: 1, name: "Traces" });
}

const trace = async (): Promise<Trace> => decodeTrace(await golden("trace.json"));

const rows = (): HTMLElement[] =>
  screen.getAllByRole("button").filter((b) => b.hasAttribute("aria-expanded"));

const original = globalThis.EventSource;

beforeEach(() => {
  FakeSource.last = undefined;
  globalThis.EventSource = FakeSource as unknown as typeof EventSource;
});

afterEach(() => {
  cleanup();
  globalThis.EventSource = original;
});

describe("TestTraces", () => {
  test.each<[string]>([["trace.json: step rows, then outside any step"]])("%s", async () => {
    // Arrange
    const value = await trace();
    // Act
    await opened(async () => value);
    await screen.findByRole("list", { name: "Steps and requests" });
    // Assert
    expect(rows().map((r) => r.textContent)).toEqual([
      'Given the project "acme/app"',
      'And the branch "main"',
      "When a commit is pushed",
      "HTTP POST https://gitlab.example/api/v4/projects/12/repository/branches",
    ]);
    expect(rows().every((r) => r.getAttribute("aria-expanded") === "false")).toBe(true);
    expect(
      screen.getByText("3 steps, 5 requests, 4:03.9 in total. Select a step to see its requests."),
    ).toBeDefined();
  });

  test.each<[string]>([["expanding the step with three requests"]])("%s", async () => {
    // Arrange
    const value = await trace();
    await opened(async () => value);
    await screen.findByRole("list", { name: "Steps and requests" });
    const step = screen.getByRole("button", { name: "When a commit is pushed" });
    // Act
    act(() => {
      fireEvent.click(step);
    });
    // Assert
    expect(step.getAttribute("aria-expanded")).toBe("true");
    expect(document.querySelector(".trace-requests-summary")?.textContent).toBe(
      "3 requests, 2 failed",
    );
    const requests = [...document.querySelectorAll(".trace-request")];
    expect(requests).toHaveLength(3);
    expect(document.querySelectorAll(".trace-failed")).toHaveLength(2);
    expect(requests[0]?.textContent).toContain(
      "https://gitlab.example/api/v4/projects/12/pipelines?sha=5e2a9b0",
    );
    const linked = [...document.querySelectorAll("a")].filter((a) =>
      (a.textContent ?? "").includes("gitlab.example"),
    );
    expect(linked).toHaveLength(0);
  });

  test.each<[string]>([["no answer yet: No trace yet."]])("%s", async () => {
    // Arrange
    // Act
    await opened(() => new Promise<Trace>(() => {}));
    // Assert
    expect(screen.getByText("No trace yet.")).toBeDefined();
    expect(screen.queryByRole("list", { name: "Steps and requests" })).toBeNull();
  });
});
