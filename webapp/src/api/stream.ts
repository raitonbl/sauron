import { ApiError } from "./client";
import { decodeEventEnvelope } from "./decoders";
import { EVENT_TYPES, type EventEnvelope } from "./types";

const CLOSED = 2;

export interface EventSourceLike {
  readonly readyState: number;
  addEventListener(type: string, listener: (e: MessageEvent<string>) => void): void;
  close(): void;
}

export type Live<S> =
  | { status: "loading" }
  | { status: "live"; state: S }
  // The last known state while the stream or the GET is retried.
  | { status: "disconnected"; state: S }
  | { status: "failed"; error: unknown };

export interface WatchOptions<S> {
  url: string;
  // With several GETs, return the smallest X-Event-Id (smallestEventId).
  load: () => Promise<{ state: S; eventId?: string }>;
  // Must be idempotent: events carry values, not deltas.
  apply: (state: S, event: EventEnvelope) => S;
  onChange: (live: Live<S>) => void;
  open?: (url: string) => EventSourceLike;
  retryDelay?: number;
}

export const stateOf = <S>(live: Live<S>): S | undefined =>
  "state" in live ? live.state : undefined;

export function smallestEventId(...ids: ReadonlyArray<string | undefined>): string | undefined {
  let smallest: string | undefined;
  for (const id of ids) {
    if (id !== undefined && (smallest === undefined || id < smallest)) {
      smallest = id;
    }
  }
  return smallest;
}

// Opens the stream before the GET and drops the buffered events the GET already holds,
// so an event that lands between the two is applied exactly once.
export function watch<S>(options: WatchOptions<S>): () => void {
  const { url, load, apply, onChange } = options;
  const open = options.open ?? ((u: string): EventSourceLike => new EventSource(u));
  const retryDelay = options.retryDelay ?? 2000;

  let stopped = false;
  let source: EventSourceLike | undefined;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let current: { state: S } | undefined;
  // Events received while a load is in flight; undefined once live.
  let buffer: EventEnvelope[] | undefined;
  // Bumped on every load and on every lost stream, so a stale answer is ignored.
  let generation = 0;
  // The browser is retrying the source by itself; its next `open` re-reads.
  let reconnecting = false;

  const publish = (live: Live<S>): void => {
    if (!stopped) {
      onChange(live);
    }
  };

  const schedule = (action: () => void): void => {
    clearTimeout(timer);
    timer = setTimeout(action, retryDelay);
  };

  const reload = (): void => {
    buffer ??= [];
    const mine = ++generation;
    load().then(
      (result) => {
        if (stopped || mine !== generation) {
          return;
        }
        const pending = buffer ?? [];
        buffer = undefined;
        const after = result.eventId;
        const state = pending
          .filter((e) => after === undefined || e.eventId > after)
          .reduce(apply, result.state);
        current = { state };
        publish({ status: "live", state });
      },
      (error: unknown) => {
        if (stopped || mine !== generation) {
          return;
        }
        if (error instanceof ApiError && error.status === 404) {
          publish({ status: "failed", error });
          source?.close();
          source = undefined;
          return;
        }
        publish(
          current === undefined
            ? { status: "failed", error }
            : { status: "disconnected", state: current.state },
        );
        schedule(reload);
      },
    );
  };

  const receive = (from: EventSourceLike, data: string): void => {
    if (stopped || from !== source) {
      return;
    }
    let envelope: EventEnvelope;
    try {
      envelope = decodeEventEnvelope(JSON.parse(data), "event");
    } catch {
      reload();
      return;
    }
    if (envelope.eventType === "StreamResetEvent") {
      reload();
      return;
    }
    if (buffer !== undefined || current === undefined) {
      buffer = [...(buffer ?? []), envelope];
      return;
    }
    const state = apply(current.state, envelope);
    if (state === current.state) {
      return;
    }
    current = { state };
    publish({ status: "live", state });
  };

  const lost = (from: EventSourceLike): void => {
    if (stopped || from !== source) {
      return;
    }
    if (from.readyState !== CLOSED) {
      // The browser keeps the source and retries with Last-Event-ID, for ever when the connection
      // is refused (sauron exited), so show the loss now and re-read on the next `open`.
      if (!reconnecting) {
        reconnecting = true;
        generation++;
        buffer = [];
        if (current !== undefined) {
          publish({ status: "disconnected", state: current.state });
        }
      }
      return;
    }
    from.close();
    source = undefined;
    reconnecting = false;
    generation++;
    if (current !== undefined) {
      publish({ status: "disconnected", state: current.state });
    }
    schedule(connect);
  };

  const reopened = (from: EventSourceLike): void => {
    if (stopped || from !== source || !reconnecting) {
      return;
    }
    reconnecting = false;
    reload();
  };

  const connect = (): void => {
    const opened = open(url);
    source = opened;
    buffer = [];
    for (const type of EVENT_TYPES) {
      opened.addEventListener(type, (e) => receive(opened, e.data));
    }
    opened.addEventListener("error", () => lost(opened));
    opened.addEventListener("open", () => reopened(opened));
    reload();
  };

  publish({ status: "loading" });
  connect();

  return (): void => {
    stopped = true;
    clearTimeout(timer);
    source?.close();
    source = undefined;
  };
}
