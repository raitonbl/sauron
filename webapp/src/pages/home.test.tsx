import { afterEach, beforeEach, describe, expect, jest, test } from "bun:test";
import { join } from "node:path";
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { type ApiClient, ApiError, type Listed } from "../api/client";
import { arr } from "../api/decode";
import { decodeApiErrorBody, decodeExecution, decodeInfo } from "../api/decoders";
import type { Execution, Info } from "../api/types";
import { Home } from "./home";

const GOLDEN = join(import.meta.dir, "../../../cli/internal/web/rest/testdata/golden");

const golden = (name: string): Promise<unknown> => Bun.file(join(GOLDEN, name)).json();

const info: Info = decodeInfo(await golden("info.json"));

// Stands in for the browser's EventSource, which happy-dom does not provide.
class FakeSource {
  static last: FakeSource | undefined;
  readyState = 1;
  private readonly listeners = new Map<string, ((e: MessageEvent<string>) => void)[]>();

  constructor(readonly url: string) {
    FakeSource.last = this;
  }

  addEventListener(type: string, listener: (e: MessageEvent<string>) => void): void {
    this.listeners.set(type, [...(this.listeners.get(type) ?? []), listener]);
  }

  close(): void {
    this.readyState = 2;
  }

  emit(type: string, envelope: unknown): void {
    const event = new MessageEvent<string>(type, { data: JSON.stringify(envelope) });
    for (const listener of this.listeners.get(type) ?? []) {
      listener(event);
    }
  }

  fail(): void {
    this.readyState = 2;
    for (const listener of this.listeners.get("error") ?? []) {
      listener(new MessageEvent<string>("error"));
    }
  }
}

function source(): FakeSource {
  if (FakeSource.last === undefined) {
    throw new Error("no stream opened");
  }
  return FakeSource.last;
}

async function executions(): Promise<Listed<Execution>> {
  const items = arr(decodeExecution)(await golden("execution-list.json"));
  return { items, totalCount: items.length, resultCount: items.length, eventId: "01M8GP0000" };
}

async function apiError(status: number, code: string): Promise<ApiError> {
  return new ApiError(status, decodeApiErrorBody(await golden(`error/${code}.json`)));
}

function clientWith(overrides: Partial<ApiClient>): ApiClient {
  // Home calls only these three.
  return {
    listExecutions: executions,
    cancelExecution: () => new Promise(() => {}),
    deleteExecution: () => new Promise(() => {}),
    ...overrides,
  } as unknown as ApiClient;
}

function card(name: string): HTMLElement {
  return screen.getByRole("article", { name });
}

function actions(name: string): string[] {
  return [...card(name).querySelectorAll("a, button")].map((e) => e.textContent ?? "");
}

const original = globalThis.EventSource;

beforeEach(() => {
  FakeSource.last = undefined;
  globalThis.EventSource = FakeSource as unknown as typeof EventSource;
  window.history.replaceState(null, "", "/");
});

afterEach(() => {
  cleanup();
  jest.useRealTimers();
  globalThis.EventSource = original;
});

describe("TestHome", () => {
  test.each<[string, string, string[], string | undefined]>([
    ["RUNNING: Open and Stop", "Release check", ["Open", "Stop"], undefined],
    ["CANCELLING: Open only", "Hotfix 0.0.9", ["Open"], "1 still running"],
    ["COMPLETE: Open, Report and Remove", "Release 0.0.8", ["Open", "Report", "Remove"], undefined],
    [
      "FAILED: Open, Report and Remove",
      "Merge request checks",
      ["Open", "Report", "Remove"],
      undefined,
    ],
  ])("%s", async (_, name, expected, text) => {
    // Arrange
    const client = clientWith({});
    // Act
    render(<Home client={client} info={info} />);
    // Assert
    expect(await screen.findByRole("heading", { name: "3 executions running" })).toBeDefined();
    expect(screen.getByText("6 in total. Open one to watch it live.")).toBeDefined();
    expect(screen.getAllByRole("article")).toHaveLength(6);
    expect(screen.queryByText(/DRAINING/i)).toBeNull();
    expect(source().url).toBe("/api/v1/event");
    expect(actions(name)).toEqual(expected);
    if (text !== undefined) {
      expect(card(name).textContent).toContain(text);
    }
  });

  test.each<[string, Execution[], string, string]>([
    ["nothing yet", [], "No executions running", "Nothing has run yet. Start one with New."],
  ])("%s", async (_, items, heading, line) => {
    // Arrange
    const client = clientWith({
      listExecutions: async () => ({ items, totalCount: 0, resultCount: 0 }),
    });
    // Act
    render(<Home client={client} info={info} />);
    // Assert
    expect(await screen.findByRole("heading", { name: heading })).toBeDefined();
    expect(screen.getByText(line)).toBeDefined();
  });
});

describe("TestHomeLive", () => {
  test.each<[string, () => Promise<void>, number]>([
    [
      "ExecutionCreateEvent: a seventh row",
      async () => {
        const envelope = (await golden("event/ExecutionCreateEvent.json")) as {
          eventId: string;
          event: { execution: Record<string, unknown> };
        };
        const fresh = {
          ...envelope,
          eventId: "01M8GP9999",
          event: {
            execution: { ...envelope.event.execution, id: "01M8GP9999NEW", name: "Fresh run" },
          },
        };
        source().emit("ExecutionCreateEvent", fresh);
      },
      7,
    ],
    [
      "ExecutionDeleteEvent: the row is gone",
      async () => {
        const envelope = (await golden("event/ExecutionDeleteEvent.json")) as { eventId: string };
        source().emit("ExecutionDeleteEvent", { ...envelope, eventId: "01M8GP9999" });
      },
      5,
    ],
  ])("%s", async (_, emit, rows) => {
    // Arrange
    render(<Home client={clientWith({})} info={info} />);
    await screen.findByRole("heading", { name: "3 executions running" });
    // Act
    await act(emit);
    // Assert
    expect(screen.getAllByRole("article")).toHaveLength(rows);
  });

  test.each<[string]>([["disconnected: banner shows and clocks stop"]])("%s", async () => {
    // Arrange
    jest.useFakeTimers();
    const first = await executions();
    const listExecutions = jest
      .fn(() => new Promise<Listed<Execution>>(() => {}))
      .mockImplementationOnce(async () => first);
    render(<Home client={clientWith({ listExecutions })} info={info} />);
    await act(async () => {
      await Promise.resolve();
    });
    await act(async () => {
      await Promise.resolve();
    });
    const clockOf = (): string =>
      card("Release check").querySelector(".execution-clock")?.textContent ?? "";
    // Act
    act(() => source().fail());
    const before = clockOf();
    act(() => {
      jest.advanceTimersByTime(2000);
    });
    // Assert
    expect(screen.getByRole("status").textContent).toContain("Connection to Sauron lost");
    expect(clockOf()).toBe(before);
  });
});

describe("TestHomeRemove", () => {
  test.each<[string]>([["NOT_FINISHED: reason shown, row kept"]])("%s", async () => {
    // Arrange
    const failure = await apiError(409, "NOT_FINISHED");
    const deleteExecution = jest.fn(async (_id: string): Promise<void> => {
      throw failure;
    });
    render(<Home client={clientWith({ deleteExecution })} info={info} />);
    const remove = within(await screen.findByRole("article", { name: "Release 0.0.8" })).getByRole(
      "button",
      { name: "Remove" },
    );
    // Act
    await act(async () => {
      remove.click();
    });
    // Assert
    expect(deleteExecution).toHaveBeenCalledWith("01M8DWVHC0XHXYXY6YN04Z7NS4");
    expect(card("Release 0.0.8")).toBeDefined();
    expect(screen.getByRole("alert").textContent).toContain("the execution has not finished");
  });
});

describe("TestHomeStop", () => {
  test.each<[string]>([["Stop opens the dialog and cancels"]])("%s", async () => {
    // Arrange
    const [cancelled] = (await executions()).items;
    if (cancelled === undefined) {
      throw new Error("execution-list.json is empty");
    }
    const cancelExecution = jest.fn(async (_id: string) => cancelled);
    render(<Home client={clientWith({ cancelExecution })} info={info} />);
    const stop = within(await screen.findByRole("article", { name: "Release check" })).getByRole(
      "button",
      { name: "Stop" },
    );
    act(() => stop.click());
    const input = screen.getByLabelText<HTMLInputElement>("Type Release check to confirm");
    fireEvent.change(input, { target: { value: "Release check" } });
    // Act
    await act(async () => {
      within(document.querySelector("dialog") as HTMLElement)
        .getByRole("button", { name: "Stop", hidden: true })
        .click();
    });
    // Assert
    expect(cancelExecution).toHaveBeenCalledWith("01M8GP3TQRW088ZJQAN1ZWNZ86");
    expect(document.querySelector("dialog")).toBeNull();
  });
});

describe("TestHomeReport", () => {
  test.each<[string, string, string]>([
    [
      "Report opens the dialog with that execution's paths",
      "Release 0.0.8",
      "/home/dev/cli/reports/release-0.0.8",
    ],
  ])("%s", async (_, name, report) => {
    // Arrange
    render(<Home client={clientWith({})} info={info} />);
    const button = within(await screen.findByRole("article", { name })).getByRole("button", {
      name: "Report",
    });
    // Act
    act(() => button.click());
    // Assert
    expect(screen.getByLabelText<HTMLInputElement>("Report").value).toBe(report);
    act(() => screen.getByRole("button", { name: "Close", hidden: true }).click());
    expect(document.querySelector("dialog")).toBeNull();
  });
});
