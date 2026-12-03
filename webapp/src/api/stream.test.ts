import { afterEach, beforeEach, describe, expect, jest, test } from "bun:test";
import { join } from "node:path";
import { ApiError } from "./client";
import { decodeApiErrorBody } from "./decoders";
import { type EventSourceLike, type Live, smallestEventId, watch } from "./stream";

const GOLDEN = join(import.meta.dir, "../../../cli/internal/console/server/rest/testdata/golden");

type State = string[];
type Loaded = { state: State; eventId?: string };

const NOOP = 99;
const id = (n: number): string => `01JE00000000000000000000${String(n).padStart(2, "0")}`;

class FakeSource implements EventSourceLike {
  readyState = 1;
  closed = false;
  private readonly listeners = new Map<string, ((e: MessageEvent<string>) => void)[]>();

  addEventListener(type: string, listener: (e: MessageEvent<string>) => void): void {
    this.listeners.set(type, [...(this.listeners.get(type) ?? []), listener]);
  }

  close(): void {
    this.closed = true;
    this.readyState = 2;
  }

  emit(type: string, envelope: unknown): void {
    const event = new MessageEvent<string>(type, { data: JSON.stringify(envelope) });
    for (const listener of this.listeners.get(type) ?? []) {
      listener(event);
    }
  }

  fail(readyState: number): void {
    this.readyState = readyState;
    this.dispatch("error");
  }

  reopen(): void {
    this.readyState = 1;
    this.dispatch("open");
  }

  private dispatch(type: string): void {
    const event = new MessageEvent<string>(type);
    for (const listener of this.listeners.get(type) ?? []) {
      listener(event);
    }
  }
}

interface Deferred {
  resolve: (value: Loaded) => void;
  reject: (error: unknown) => void;
}

class Harness {
  readonly changes: Live<State>[] = [];
  readonly sources: FakeSource[] = [];
  readonly loads: Deferred[] = [];
  readonly calls: string[] = [];
  readonly stop: () => void;

  constructor() {
    this.stop = watch<State>({
      url: "/api/v1/event",
      load: () =>
        new Promise<Loaded>((resolve, reject) => {
          this.calls.push("load");
          this.loads.push({ resolve, reject });
        }),
      // The event NOOP is not this state's, so apply returns the same state.
      apply: (s, e) => (e.eventId === id(NOOP) ? s : [...s, e.eventId]),
      onChange: (live) => this.changes.push(live),
      open: () => {
        this.calls.push("open");
        const source = new FakeSource();
        this.sources.push(source);
        return source;
      },
    });
  }

  get source(): FakeSource {
    const source = this.sources.at(-1);
    if (source === undefined) {
      throw new Error("no source opened");
    }
    return source;
  }

  emit(n: number): void {
    this.source.emit("ExecutionDeleteEvent", {
      eventId: id(n),
      eventTime: "2026-11-28T10:00:00Z",
      eventType: "ExecutionDeleteEvent",
      event: { execution: { id: "01JX0000000000000000000000" } },
    });
  }

  reset(n: number): void {
    this.source.emit("StreamResetEvent", {
      eventId: id(n),
      eventTime: "2026-11-28T10:00:00Z",
      eventType: "StreamResetEvent",
      event: {},
    });
  }

  async resolve(value: Loaded): Promise<void> {
    this.load().resolve(value);
    await flush();
  }

  async reject(error: unknown): Promise<void> {
    this.load().reject(error);
    await flush();
  }

  private load(): Deferred {
    const load = this.loads.at(-1);
    if (load === undefined) {
      throw new Error("no load started");
    }
    return load;
  }

  loadCount(): number {
    return this.calls.filter((c) => c === "load").length;
  }

  openCount(): number {
    return this.calls.filter((c) => c === "open").length;
  }
}

async function flush(): Promise<void> {
  for (let i = 0; i < 10; i++) {
    await Promise.resolve();
  }
}

async function apiError(status: number, file?: string): Promise<ApiError> {
  const body =
    file === undefined
      ? { code: "INTERNAL" as const, reason: "boom" }
      : decodeApiErrorBody(await Bun.file(join(GOLDEN, file)).json());
  return new ApiError(status, body);
}

const loading: Live<State> = { status: "loading" };
const live = (state: State): Live<State> => ({ status: "live", state });

describe("TestWatch", () => {
  beforeEach(() => {
    jest.useFakeTimers();
  });
  afterEach(() => {
    jest.useRealTimers();
  });

  interface Row {
    name: string;
    act: (h: Harness) => Promise<void>;
    assert: (h: Harness) => void;
  }

  const rows: Row[] = [
    {
      name: "buffered event with id ≤ X-Event-Id is dropped",
      act: async (h) => {
        h.emit(1);
        h.emit(2);
        await h.resolve({ state: [], eventId: id(2) });
      },
      assert: (h) => expect(h.changes).toEqual([loading, live([])]),
    },
    {
      name: "buffered event with id > X-Event-Id is applied once",
      act: async (h) => {
        h.emit(2);
        h.emit(3);
        await h.resolve({ state: [], eventId: id(2) });
      },
      assert: (h) => expect(h.changes).toEqual([loading, live([id(3)])]),
    },
    {
      name: "load without X-Event-Id keeps every buffered event",
      act: async (h) => {
        h.emit(1);
        await h.resolve({ state: [] });
      },
      assert: (h) => expect(h.changes.at(-1)).toEqual(live([id(1)])),
    },
    {
      name: "later events apply in order",
      act: async (h) => {
        await h.resolve({ state: [], eventId: id(3) });
        h.emit(4);
        h.emit(5);
      },
      assert: (h) => expect(h.changes.at(-1)).toEqual(live([id(4), id(5)])),
    },
    {
      name: "an event that changes nothing publishes nothing",
      act: async (h) => {
        await h.resolve({ state: [], eventId: id(1) });
        h.emit(NOOP);
      },
      assert: (h) => expect(h.changes).toEqual([loading, live([])]),
    },
    {
      name: "the stream is opened before the GET",
      act: async () => {},
      assert: (h) => expect(h.calls.indexOf("open")).toBeLessThan(h.calls.indexOf("load")),
    },
    {
      name: "StreamResetEvent re-reads",
      act: async (h) => {
        await h.resolve({ state: [], eventId: id(1) });
        h.reset(2);
        await h.resolve({ state: ["fresh"] });
      },
      assert: (h) => {
        expect(h.loadCount()).toBe(2);
        expect(h.changes.at(-1)).toEqual(live(["fresh"]));
      },
    },
    {
      name: "stream closes: disconnected, then reopened",
      act: async (h) => {
        await h.resolve({ state: ["a"], eventId: id(1) });
        h.source.fail(2);
        jest.advanceTimersByTime(2000);
        await h.resolve({ state: ["b"], eventId: id(2) });
      },
      assert: (h) => {
        expect(h.changes).toEqual([
          loading,
          live(["a"]),
          { status: "disconnected", state: ["a"] },
          live(["b"]),
        ]);
        expect(h.openCount()).toBe(2);
        expect(h.sources[0]?.closed).toBe(true);
      },
    },
    {
      name: "browser is reconnecting: disconnected once, then re-read on open",
      act: async (h) => {
        await h.resolve({ state: ["a"], eventId: id(1) });
        h.source.fail(0);
        h.source.fail(0);
        jest.advanceTimersByTime(10_000);
        h.source.reopen();
        await h.resolve({ state: ["b"], eventId: id(2) });
      },
      assert: (h) => {
        expect(h.changes).toEqual([
          loading,
          live(["a"]),
          { status: "disconnected", state: ["a"] },
          live(["b"]),
        ]);
        expect(h.openCount()).toBe(1);
        expect(h.loadCount()).toBe(2);
        expect(h.source.closed).toBe(false);
      },
    },
    {
      name: "load answering while the browser reconnects is ignored",
      act: async (h) => {
        await h.resolve({ state: ["a"], eventId: id(1) });
        h.reset(2);
        h.source.fail(0);
        await h.resolve({ state: ["stale"], eventId: id(2) });
      },
      assert: (h) =>
        expect(h.changes).toEqual([loading, live(["a"]), { status: "disconnected", state: ["a"] }]),
    },
    {
      name: "first open is not a reconnection",
      act: async (h) => {
        h.source.reopen();
      },
      assert: (h) => expect(h.loadCount()).toBe(1),
    },
    {
      name: "GET answers 404: failed with NOT_FOUND",
      act: async (h) => {
        await h.reject(await apiError(404, "error/NOT_FOUND.json"));
        jest.advanceTimersByTime(10_000);
      },
      assert: (h) => {
        const last = h.changes.at(-1);
        expect(last?.status).toBe("failed");
        if (last?.status === "failed") {
          expect(last.error).toBeInstanceOf(ApiError);
          expect(last.error instanceof ApiError && last.error.body.code).toBe("NOT_FOUND");
        }
        expect(h.source.closed).toBe(true);
        expect(h.loadCount()).toBe(1);
        expect(h.openCount()).toBe(1);
      },
    },
    {
      name: "GET answers 500: retried",
      act: async (h) => {
        await h.reject(await apiError(500));
        jest.advanceTimersByTime(2000);
      },
      assert: (h) => {
        expect(h.changes.at(-1)?.status).toBe("failed");
        expect(h.loadCount()).toBe(2);
        expect(h.source.closed).toBe(false);
      },
    },
    {
      name: "GET fails after live: disconnected with the last state, then retried",
      act: async (h) => {
        await h.resolve({ state: ["a"], eventId: id(1) });
        h.reset(2);
        await h.reject(await apiError(500));
        jest.advanceTimersByTime(2000);
      },
      assert: (h) => {
        expect(h.changes).toEqual([loading, live(["a"]), { status: "disconnected", state: ["a"] }]);
        expect(h.loadCount()).toBe(3);
      },
    },
    {
      name: "undecodable event re-reads",
      act: async (h) => {
        h.source.emit("ExecutionDeleteEvent", { eventType: "Nope" });
      },
      assert: (h) => expect(h.loadCount()).toBe(2),
    },
    {
      name: "stale load after a re-read is ignored",
      act: async (h) => {
        h.reset(1);
        h.loads[0]?.resolve({ state: ["stale"], eventId: id(1) });
        await flush();
        await h.resolve({ state: ["fresh"], eventId: id(1) });
      },
      assert: (h) => expect(h.changes).toEqual([loading, live(["fresh"])]),
    },
    {
      name: "stop silences everything",
      act: async (h) => {
        h.stop();
        h.emit(1);
        await h.resolve({ state: [] });
        jest.advanceTimersByTime(10_000);
      },
      assert: (h) => {
        expect(h.changes).toEqual([loading]);
        expect(h.source.closed).toBe(true);
      },
    },
  ];

  test.each(rows)("$name", async ({ act, assert }) => {
    // Arrange
    const h = new Harness();

    // Act
    await act(h);

    // Assert
    assert(h);
  });
});

describe("TestSmallestEventId", () => {
  test.each<{ name: string; ids: (string | undefined)[]; want: string | undefined }>([
    {
      name: "the smallest of several, undefined ignored",
      ids: [id(5), undefined, id(3)],
      want: id(3),
    },
    { name: "none", ids: [], want: undefined },
    { name: "only undefined", ids: [undefined], want: undefined },
  ])("$name", ({ ids, want }) => {
    // Arrange
    const input = ids;

    // Act
    const got = smallestEventId(...input);

    // Assert
    expect(got).toBe(want);
  });
});
