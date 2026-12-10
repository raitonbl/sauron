import { afterEach, beforeEach, describe, expect, test } from "bun:test";
import { act, cleanup, render, screen, within } from "@testing-library/react";
import { apiError, executionClient, FakeSource, golden, LOADED_AT, source } from "../../tests/live";
import type { ApiClient } from "../api/client";
import { decodeExecution } from "../api/decoders";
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
  const counters = document.querySelector<HTMLElement>('section[aria-label="Scenario counts"]');
  if (counters === null) {
    throw new Error("no counters");
  }
  const label = within(counters).getByText(state, { selector: "dt" });
  return label.nextElementSibling?.textContent ?? "";
}

const region = (name: string): HTMLElement => screen.getByRole("region", { name });

async function opened(client: ApiClient = executionClient()): Promise<void> {
  render(<ExecutionLive client={client} executionId={EXECUTION_ID} />);
  await screen.findByRole("heading", { name: "Watching 3 scenarios" });
}

// The execution changes state, with these members over the fixture's.
async function changed(overrides: Record<string, unknown>): Promise<void> {
  const change = await envelope("ExecutionStateChangeEvent");
  await act(async () => {
    source().emit("ExecutionStateChangeEvent", {
      ...change,
      event: {
        execution: { ...(change.event.execution as Record<string, unknown>), ...overrides },
      },
    });
  });
}

const STOPPED = { state: "STOPPED", completionDate: "2026-11-28T09:20:00Z" };

const actions = (): (string | null)[] =>
  [
    ...document.querySelectorAll(".live-actions > :is(a, button), .live-actions .locked > button"),
  ].map((b) => b.textContent);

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
    expect(actions()).toEqual(["Report", "Stop"]);
    const report = screen.getByRole("button", { name: "Report" });
    expect(report.getAttribute("aria-disabled")).toBe("true");
    expect(
      document.getElementById(report.getAttribute("aria-describedby") ?? "")?.textContent,
    ).toBe("The report can be opened when the execution finishes.");
    act(() => report.click());
    expect(screen.queryByRole("dialog", { hidden: true })).toBeNull();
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
    expect(document.querySelector(".live-meta")?.textContent).toBe("All 5 files, 27 scenarios");
    const trail = within(screen.getByRole("navigation", { name: "Breadcrumb" }));
    expect(trail.getAllByRole("link").map((a) => a.getAttribute("href"))).toEqual([
      "/",
      "/project/features",
    ]);
    expect(document.querySelector(".squares-legend")?.textContent).toBe(
      "One square is one scenarioPassedFailedRunningNot run",
    );
  });

  test.each<[string]>([["a Git project's execution: the ref and commit it read"]])(
    "%s",
    async () => {
      // Arrange
      const execution = decodeExecution({
        ...((await golden("execution.json")) as Record<string, unknown>),
        ref: "main",
        commit: "4f2a9c1d8e0b",
      });
      const client = executionClient({
        getExecution: async () => ({ value: execution, eventId: LOADED_AT }),
      });
      // Act
      await opened(client);
      // Assert
      expect(document.querySelector(".live-meta")?.textContent).toBe(
        "main at 4f2a9c1All 5 files, 27 scenarios",
      );
    },
  );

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
      "ExecutionStateChangeEvent STOPPED: Report, Retry and Remove; how it ended as the title",
      () => changed(STOPPED),
      () => {
        expect(actions()).toEqual(["Report", "Retry", "Remove"]);
        expect(screen.getByRole("button", { name: "Report" }).hasAttribute("aria-disabled")).toBe(
          false,
        );
        expect(
          screen
            .getByRole("link", {
              name: /^Retry: open New execution with the scenarios, parameter values and concurrency of ./,
            })
            .getAttribute("href"),
        ).toBe(`/project/features/run?from=${EXECUTION_ID}`);
        expect(screen.getByRole("button", { name: "Remove Release check" })).toBeDefined();
        expect(screen.queryByText("LIVE")).toBeNull();
        expect(
          screen.getByRole("heading", { level: 1, name: "Stopped at 14 of 27" }),
        ).toBeDefined();
        expect(
          screen.getByText("Stopped after 00:20:00. 13 scenarios did not finish."),
        ).toBeDefined();
        expect(document.querySelector(".live-status .badge")?.textContent).toBe("CANCELLED");
      },
    ],
    [
      "ExecutionStateChangeEvent CANCELLING: the pill, what it waits for, both buttons locked",
      () => changed({ state: "CANCELLING" }),
      () => {
        expect(screen.queryByText("LIVE")).toBeNull();
        expect(document.querySelector(".live-status .badge")?.textContent).toBe("CANCELLING");
        expect(
          screen.getByRole("heading", { level: 1, name: "Stopping 3 scenarios" }),
        ).toBeDefined();
        expect(
          screen.getByText(
            "Waiting for the 3 running scenarios to stop. The 8 pending ones will not start.",
          ),
        ).toBeDefined();
        expect(actions()).toEqual(["Report", "Stopping"]);
        for (const name of ["Report", "Stopping"]) {
          expect(screen.getByRole("button", { name }).getAttribute("aria-disabled")).toBe("true");
        }
        expect(
          screen.getByText("The report can be opened when the execution finishes."),
        ).toBeDefined();
      },
    ],
    [
      "ExecutionDeleteEvent: removed, with links to its project and Home",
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
        expect(screen.getByRole("link", { name: "Back to features" }).getAttribute("href")).toBe(
          "/project/features",
        );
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
    await changed(STOPPED);
    // Act
    act(() => screen.getByRole("button", { name: "Report" }).click());
    // Assert
    expect(screen.getByRole("dialog", { name: /^Access the report$/, hidden: true })).toBeDefined();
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

  const NO_COUNT = {
    PENDING: 0,
    RUNNING: 0,
    PASSED: 0,
    FAILED: 0,
    ERRORED: 0,
    SKIPPED: 0,
    CANCELLED: 0,
  };

  test.each<[string, string | undefined, string, string, string | undefined]>([
    [
      "NOT_STARTED",
      "NOT_STARTED",
      "The run could not be started",
      "Sauron could not start the run. No scenario was run.",
      "/configuration",
    ],
    [
      "PROJECT",
      "PROJECT",
      "The project could not be read",
      "Sauron could not read the project when the run began. No scenario was run.",
      "/project/features/settings",
    ],
    [
      "INTERRUPTED",
      "INTERRUPTED",
      "Sauron stopped while it ran",
      "Sauron was stopped before the execution finished. No scenario was run.",
      undefined,
    ],
    [
      "INTERNAL",
      "INTERNAL",
      "Sauron hit an error",
      "The execution ended on an error Sauron did not expect. No scenario was run.",
      undefined,
    ],
    [
      "no code, as an older record",
      undefined,
      "Sauron hit an error",
      "The execution ended on an error Sauron did not expect. No scenario was run.",
      undefined,
    ],
  ])(
    "ERRORED, %s: what failed and what to do, in the counters' place",
    async (_, errorCode, title, cause, href) => {
      // Arrange
      await opened();
      // Act
      await changed({
        state: "ERRORED",
        error: "engine: no reply in 30s",
        ...(errorCode === undefined ? {} : { errorCode }),
        startDate: undefined,
        completionDate: "2026-11-28T09:00:36Z",
        scenarioCount: NO_COUNT,
      });
      // Assert
      expect(screen.getByRole("heading", { level: 1, name: "Stopped by an error" })).toBeDefined();
      expect(screen.getByText("It ended before any scenario finished.")).toBeDefined();
      expect(document.querySelector(".live-clock")?.textContent).toBe("00:00:41");
      const alert = screen.getByRole("alert");
      expect(within(alert).getByRole("heading", { level: 2, name: title })).toBeDefined();
      expect(within(alert).getByText(cause)).toBeDefined();
      expect(alert.querySelector("pre")?.textContent).toBe("engine: no reply in 30s");
      expect(alert.textContent).toContain("The report holds the full error.");
      expect(within(alert).queryByRole("link")?.getAttribute("href")).toBe(href);
      expect(document.querySelector('section[aria-label="Scenario counts"]')).toBeNull();
      expect(screen.queryByRole("img", { name: /^Progress/ })).toBeNull();
      expect(actions()).toEqual(["Report", "Retry", "Remove"]);
    },
  );

  test.each<[string, boolean]>([
    ["Remove asks first, then removes the execution and opens its project", true],
    ["Remove that fails: the failure in the dialog, the page kept", false],
  ])("%s", async (_, removes) => {
    // Arrange
    const failure = await apiError(409, "NOT_FINISHED");
    const removed: string[] = [];
    await opened(
      executionClient({
        deleteExecution: async (id) => {
          removed.push(id);
          if (!removes) {
            throw failure;
          }
        },
      }),
    );
    await changed(STOPPED);
    // Act
    act(() => screen.getByRole("button", { name: "Remove Release check" }).click());
    const dialog = screen.getByRole("dialog", { name: /^Remove Release check/, hidden: true });
    expect(removed).toEqual([]);
    expect(dialog.textContent).toContain("Its report is deleted.");
    await act(async () =>
      within(dialog).getByRole("button", { name: "Remove execution", hidden: true }).click(),
    );
    // Assert
    expect(removed).toEqual([EXECUTION_ID]);
    expect(window.location.pathname).toBe(
      removes ? "/project/features" : `/execution/${EXECUTION_ID}`,
    );
    expect(within(dialog).queryByRole("alert", { hidden: true }) === null).toBe(removes);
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
