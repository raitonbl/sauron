import { afterEach, beforeEach, describe, expect, jest, test } from "bun:test";
import { act, cleanup, renderHook } from "@testing-library/react";
import { golden, listed, settle } from "../../tests/live";
import type { ApiClient, Listed } from "../api/client";
import { arr } from "../api/decode";
import { decodeLogEntry } from "../api/decoders";
import type { LogEntry } from "../api/types";
import type { LogTail } from "../state/log";
import { useLogTail } from "./use-log-tail";

const EXECUTION_ID = "01M8GP3TQRW088ZJQAN1ZWNZ86";
const SCENARIO_ID = "01M8GP3TQRW088ZJQAN1ZWNZ87";

type ListLog = ApiClient["listLog"];

const LINES = arr(decodeLogEntry)(await golden("log.json"));

// The first read answers every line; every later read finds nothing new.
const answering = (): jest.Mock<ListLog> =>
  jest.fn<ListLog>(
    async (_e, _s, offset): Promise<Listed<LogEntry>> => ({
      ...listed(offset === 0 ? LINES : []),
      totalCount: LINES.length,
    }),
  );

interface Opened {
  listLog: jest.Mock<ListLog>;
  result: { current: LogTail };
  rerender: (props: { following: boolean }) => void;
}

async function opened(listLog: jest.Mock<ListLog>, following: boolean): Promise<Opened> {
  const client = { listLog } as unknown as ApiClient;
  const { result, rerender } = renderHook(
    (props: { following: boolean }) =>
      useLogTail(client, EXECUTION_ID, SCENARIO_ID, props.following),
    { initialProps: { following } },
  );
  await act(settle);
  return { listLog, result, rerender };
}

beforeEach(() => {
  jest.useFakeTimers();
});

afterEach(() => {
  cleanup();
  jest.useRealTimers();
});

describe("TestUseLogTail", () => {
  test.each<[string]>([["following turned off: exactly one last read, then no polling"]])(
    "%s",
    async () => {
      // Arrange
      const { listLog, rerender } = await opened(answering(), true);
      const before = listLog.mock.calls.length;

      // Act
      rerender({ following: false });
      await act(settle);
      await act(async () => {
        jest.advanceTimersByTime(10_000);
        await settle();
      });

      // Assert
      expect(listLog.mock.calls.length).toBe(before + 1);
    },
  );

  test.each<[string]>([["a late page for an offset already read is not appended"]])(
    "%s",
    async () => {
      // Arrange
      const answers: ((page: Listed<LogEntry>) => void)[] = [];
      const listLog = jest.fn<ListLog>(
        () =>
          new Promise<Listed<LogEntry>>((resolve) => {
            answers.push(resolve);
          }),
      );
      const { result, rerender } = await opened(listLog, true);
      rerender({ following: false });
      await act(settle);
      const [first, second] = answers;
      const page = { ...listed(LINES), totalCount: LINES.length };
      await act(async () => {
        second?.(page);
        await settle();
      });

      // Act
      await act(async () => {
        first?.(page);
        await settle();
      });

      // Assert
      expect(answers).toHaveLength(2);
      expect(result.current.lines).toHaveLength(LINES.length);
    },
  );

  test.each<[string]>([["a poll that finds nothing keeps the same tail"]])("%s", async () => {
    // Arrange
    const { result } = await opened(answering(), true);
    const before = result.current;

    // Act
    await act(async () => {
      jest.advanceTimersByTime(2000);
      await settle();
    });

    // Assert
    expect(result.current).toBe(before);
    expect(result.current.lines).toHaveLength(LINES.length);
  });
});
