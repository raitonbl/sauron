import { afterEach, beforeEach, describe, expect, test } from "bun:test";
import { act, cleanup, render, screen, within } from "@testing-library/react";
import { apiError, executionClient, FakeSource, golden, source } from "../../tests/live";
import { ExecutionLive } from "./execution-live";

const EXECUTION_ID = "01M8GP3TQRW088ZJQAN1ZWNZ86";
const PUSHED = "New push cancels the old pipeline";

interface Envelope {
  eventId: string;
  eventType: string;
  event: Record<string, unknown>;
}

const envelope = async (type: string): Promise<Envelope> =>
  (await golden(`event/${type}.json`)) as Envelope;

function counter(state: string): string {
  const counters = document.querySelector<HTMLElement>('dl[aria-label="Scenario counts"]');
  if (counters === null) {
    throw new Error("no counters");
  }
  const label = within(counters).getByText(state, { selector: "dt" });
  return label.nextElementSibling?.textContent ?? "";
}

const region = (name: string): HTMLElement => screen.getByRole("region", { name });

async function opened(): Promise<void> {
  render(<ExecutionLive client={executionClient()} executionId={EXECUTION_ID} />);
  await screen.findByRole("heading", { name: "Watching 3 scenarios" });
}

const original = globalThis.EventSource;

beforeEach(() => {
  FakeSource.last = undefined;
  globalThis.EventSource = FakeSource as unknown as typeof EventSource;
  window.history.replaceState(null, "", `/execution/${EXECUTION_ID}`);
});

afterEach(() => {
  cleanup();
  globalThis.EventSource = original;
});

describe("TestExecutionLive", () => {
  test.each<[string]>([["loaded from the fixtures"]])("%s", async () => {
    // Arrange
    // Act
    await opened();
    // Assert
    expect(source().url).toBe(`/api/v1/event?executionId=${EXECUTION_ID}`);
    expect(screen.getByText("16 of 27 finished. 8 more are pending.")).toBeDefined();
    expect(screen.getByText("LIVE")).toBeDefined();
    expect(
      [...document.querySelectorAll(".live-actions button")].map((b) => b.textContent),
    ).toEqual(["Stop"]);
    expect([...document.querySelectorAll("dt")].map((dt) => dt.textContent)).toEqual([
      "RUNNING",
      "PENDING",
      "PASSED",
      "FAILED",
      "ERRORED",
      "SKIPPED",
      "CANCELLED",
    ]);
    expect(counter("PENDING")).toBe("8");
    const running = within(region("Running now")).getAllByRole("article");
    expect(running).toHaveLength(3);
    for (const card of running) {
      expect(card.textContent).toContain("Now:");
    }
    expect(within(region("Features")).getAllByRole("article")).toHaveLength(5);
    expect(within(region("Features")).getAllByText(/, [A-Z]+$/)).toHaveLength(27);
    expect(screen.getByRole("img", { name: /^Progress: 11 passed/ })).toBeDefined();
    expect(screen.getByText("The release candidate, before the tag")).toBeDefined();
    const tags = within(screen.getByRole("list", { name: "Tags" })).getAllByRole("link");
    expect(tags.map((t) => t.getAttribute("href"))).toEqual(["/?tag=release", "/?tag=smoke"]);
  });

  test.each<[string, () => Promise<void>, () => void]>([
    [
      "ScenarioStateChangeEvent: the square and the counters follow",
      async () => {
        const change = await envelope("ScenarioStateChangeEvent");
        const event = change.event as { scenario: Record<string, unknown>; executionCount: object };
        const { currentStep: _, ...scenario } = event.scenario;
        source().emit("ScenarioStateChangeEvent", {
          ...change,
          event: {
            ...event,
            scenario: { ...scenario, state: "PASSED", finishedStepCount: 5 },
            executionCount: { ...event.executionCount, RUNNING: 2, PASSED: 12 },
          },
        });
      },
      () => {
        expect(screen.getByText(`${PUSHED}, PASSED`)).toBeDefined();
        expect(screen.queryByText(`${PUSHED}, RUNNING`)).toBeNull();
        expect(counter("RUNNING")).toBe("2");
        expect(counter("PASSED")).toBe("12");
        expect(within(region("Running now")).getAllByRole("article")).toHaveLength(2);
      },
    ],
    [
      "ExecutionStateChangeEvent STOPPED: no Stop, no LIVE, the state shown",
      async () => {
        const change = await envelope("ExecutionStateChangeEvent");
        source().emit("ExecutionStateChangeEvent", {
          ...change,
          event: {
            execution: {
              ...(change.event.execution as Record<string, unknown>),
              state: "STOPPED",
              completionDate: "2026-11-28T09:20:00Z",
            },
          },
        });
      },
      () => {
        expect(screen.queryByRole("button", { name: "Stop" })).toBeNull();
        expect(screen.getByRole("button", { name: "Report" })).toBeDefined();
        expect(
          screen
            .getByRole("link", {
              name: /^Retry: open New execution with the scenarios, parameter values and concurrency of ./,
            })
            .getAttribute("href"),
        ).toBe(`/project/features/run?from=${EXECUTION_ID}`);
        expect(screen.queryByText("LIVE")).toBeNull();
        expect(screen.getByRole("heading", { level: 1, name: "STOPPED" })).toBeDefined();
        expect(document.querySelector(".live-status .badge")?.textContent).toBe("STOPPED");
      },
    ],
    [
      "ExecutionDeleteEvent: removed, with a link Home",
      async () => {
        const change = await envelope("ExecutionDeleteEvent");
        source().emit("ExecutionDeleteEvent", {
          ...change,
          event: { execution: { id: EXECUTION_ID } },
        });
      },
      () => {
        expect(screen.getByText("This execution was removed.")).toBeDefined();
        expect(screen.getByRole("link", { name: "Back to Home" }).getAttribute("href")).toBe("/");
      },
    ],
  ])("%s", async (_, emit, check) => {
    // Arrange
    await opened();
    // Act
    await act(emit);
    // Assert
    check();
  });

  test.each<[string]>([
    ["Report opens the report dialog once the execution ended, over the live page"],
  ])("%s", async () => {
    // Arrange
    await opened();
    const change = await envelope("ExecutionStateChangeEvent");
    await act(async () => {
      source().emit("ExecutionStateChangeEvent", {
        ...change,
        event: {
          execution: {
            ...(change.event.execution as Record<string, unknown>),
            state: "STOPPED",
            completionDate: "2026-11-28T09:20:00Z",
          },
        },
      });
    });
    // Act
    act(() => screen.getByRole("button", { name: "Report" }).click());
    // Assert
    expect(screen.getByRole("dialog", { name: /^Access the Report$/, hidden: true })).toBeDefined();
    expect(window.location.pathname).toBe(`/execution/${EXECUTION_ID}`);
  });

  test.each<[string, string, RegExp]>([
    ["Stop opens the stop dialog over the live page", "Stop", /^Stop Release check/],
  ])("%s", async (_, button, title) => {
    // Arrange
    await opened();
    // Act
    act(() => screen.getByRole("button", { name: button }).click());
    // Assert
    expect(screen.getByRole("dialog", { name: title, hidden: true })).toBeDefined();
    expect(window.location.pathname).toBe(`/execution/${EXECUTION_ID}`);
    expect(
      screen.getByRole("heading", { name: "Watching 3 scenarios", hidden: true }),
    ).toBeDefined();
  });

  test.each<[string]>([["load answers NOT_FOUND: no longer exists"]])("%s", async () => {
    // Arrange
    const failure = await apiError(404, "NOT_FOUND");
    const client = executionClient({
      getExecution: async () => {
        throw failure;
      },
    });
    // Act
    render(<ExecutionLive client={client} executionId={EXECUTION_ID} />);
    // Assert
    expect((await screen.findByRole("status")).textContent).toContain("no longer exists");
  });
});
