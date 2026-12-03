import { afterEach, beforeEach, describe, expect, jest, test } from "bun:test";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { Profiler, type ProfilerOnRenderCallback } from "react";
import { FakeSource, golden, LOADED_AT, listed, preloadedClient, settle } from "../../tests/live";
import type { ApiClient, Listed } from "../api/client";
import { arr } from "../api/decode";
import { decodeLogEntry, decodeScenario } from "../api/decoders";
import type { LogEntry, Scenario } from "../api/types";
import { LogsPage } from "./logs";

const EXECUTION_ID = "01M8GP3TQRW088ZJQAN1ZWNZ86";

type ListLog = ApiClient["listLog"];

interface Opened {
  listLog: jest.Mock<ListLog>;
  scenario: Scenario;
}

// The first read answers the fixture's 12 lines; every later read finds nothing new.
async function opened(
  name: string,
  onRender: ProfilerOnRenderCallback = () => {},
): Promise<Opened> {
  const scenario = decodeScenario(await golden(name));
  const lines = arr(decodeLogEntry)(await golden("log.json"));
  const listLog = jest.fn<ListLog>(
    async (_e, _s, offset): Promise<Listed<LogEntry>> => ({
      ...listed(offset === 0 ? lines : []),
      totalCount: lines.length,
    }),
  );
  const client = await preloadedClient({
    getScenario: async () => ({ value: scenario, eventId: LOADED_AT }),
    listLog,
  });
  render(
    <Profiler id="logs" onRender={onRender}>
      <LogsPage client={client} executionId={EXECUTION_ID} scenarioId={scenario.id} />
    </Profiler>,
  );
  await act(settle);
  await act(settle);
  return { listLog, scenario };
}

const chips = (): string[] =>
  screen
    .getAllByRole("button", { pressed: false })
    .concat(screen.getAllByRole("button", { pressed: true }))
    .map((b) => b.textContent ?? "")
    .sort();

const lineItems = (): Element[] => [...document.querySelectorAll(".log-line")];

const original = globalThis.EventSource;

beforeEach(() => {
  jest.useFakeTimers();
  FakeSource.last = undefined;
  globalThis.EventSource = FakeSource as unknown as typeof EventSource;
});

afterEach(() => {
  cleanup();
  jest.useRealTimers();
  globalThis.EventSource = original;
});

describe("TestLogs", () => {
  test.each<[string]>([["running: lines, chips, and the next read after 2 s"]])("%s", async () => {
    // Arrange
    const { listLog, scenario } = await opened("scenario.json");
    // Act
    await act(async () => {
      jest.advanceTimersByTime(2000);
      await settle();
    });
    // Assert
    expect(lineItems()).toHaveLength(12);
    expect(chips()).toEqual(["All12", "Debug3", "Error0", "Info8", "Warn1"]);
    expect(screen.getByText("Following new lines")).toBeDefined();
    expect(screen.getByRole("heading", { level: 1, name: "Logs" })).toBeDefined();
    expect(listLog).toHaveBeenLastCalledWith(EXECUTION_ID, scenario.id, 12, 1000);
  });

  test.each<[string]>([["following: no commit while no line arrives"]])("%s", async () => {
    // Arrange
    let commits = 0;
    await opened("scenario.json", () => {
      commits++;
    });
    const before = commits;
    // Act
    await act(async () => {
      jest.advanceTimersByTime(10_000);
      await settle();
    });
    // Assert
    expect(commits).toBe(before);
  });

  test.each<[string]>([["finished: one read and no following"]])("%s", async () => {
    // Arrange
    const { listLog } = await opened("scenario-failed.json");
    // Act
    await act(async () => {
      jest.advanceTimersByTime(6000);
      await settle();
    });
    // Assert
    expect(listLog).toHaveBeenCalledTimes(1);
    expect(screen.queryByText("Following new lines")).toBeNull();
    expect(lineItems()).toHaveLength(12);
  });

  test.each<[string, number, number[]]>([
    ["finished, 2500 lines: read page after page", 2500, [0, 1000, 2000]],
    ["finished, exactly one page: one read", 1000, [0]],
  ])("%s", async (_, total, wantOffsets) => {
    // Arrange
    const scenario = decodeScenario(await golden("scenario-failed.json"));
    const all = Array.from({ length: total }, (_, i): LogEntry => ({ message: `line ${i}` }));
    const listLog = jest.fn<ListLog>(
      async (_e, _s, offset, limit): Promise<Listed<LogEntry>> => ({
        ...listed(all.slice(offset, offset + limit)),
        totalCount: all.length,
      }),
    );
    const client = await preloadedClient({
      getScenario: async () => ({ value: scenario, eventId: LOADED_AT }),
      listLog,
    });
    // Act
    render(<LogsPage client={client} executionId={EXECUTION_ID} scenarioId={scenario.id} />);
    for (let i = 0; i < 6; i++) {
      await act(settle);
    }
    // Assert
    expect(listLog.mock.calls.map(([, , offset]) => offset)).toEqual(wantOffsets);
    expect(lineItems()).toHaveLength(total);
  });

  test.each<[string, () => void, number]>([
    [
      "chip Warn: the one warning",
      () => fireEvent.click(screen.getByRole("button", { name: /^Warn/ })),
      1,
    ],
    [
      "chip Info: DEBUG lines left out",
      () => fireEvent.click(screen.getByRole("button", { name: /^Info/ })),
      8,
    ],
    [
      "chip Debug: the three debug lines",
      () => fireEvent.click(screen.getByRole("button", { name: /^Debug/ })),
      3,
    ],
    [
      "search in any case",
      () =>
        fireEvent.change(screen.getByLabelText("Search the log"), {
          target: { value: "PIPELINE" },
        }),
      5,
    ],
  ])("%s", async (_, act_, want) => {
    // Arrange
    await opened("scenario-failed.json");
    // Act
    act(act_);
    // Assert
    expect(lineItems()).toHaveLength(want);
  });

  test.each<[string]>([["no lines: No lines yet."]])("%s", async () => {
    // Arrange
    const scenario = decodeScenario(await golden("scenario-failed.json"));
    const client = await preloadedClient({
      getScenario: async () => ({ value: scenario, eventId: LOADED_AT }),
      listLog: async () => listed<LogEntry>([]),
    });
    // Act
    render(<LogsPage client={client} executionId={EXECUTION_ID} scenarioId={scenario.id} />);
    await act(settle);
    // Assert
    expect(screen.getByText("No lines yet.")).toBeDefined();
  });
});
