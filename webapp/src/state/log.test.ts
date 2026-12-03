import { describe, expect, test } from "bun:test";
import { golden, listed } from "../../tests/live";
import type { Listed } from "../api/client";
import { arr } from "../api/decode";
import { decodeLogEntry } from "../api/decoders";
import type { LogEntry } from "../api/types";
import {
  appendLog,
  EMPTY_TAIL,
  filterLog,
  type LogLevel,
  type LogTail,
  levelChips,
  levelOf,
} from "./log";

const lines = async (): Promise<LogEntry[]> => arr(decodeLogEntry)(await golden("log.json"));

const line = (message: string, level?: string): LogEntry => ({
  message,
  ...(level === undefined ? {} : { level }),
});

describe("TestAppendLog", () => {
  test.each<[string, (all: LogEntry[]) => [LogTail, Listed<LogEntry>, number], number, boolean]>([
    ["empty + 12 at offset 0", (all) => [EMPTY_TAIL, listed(all), 0], 12, false],
    [
      "12 + 3 at offset 12",
      (all) => [{ lines: all, total: 12 }, listed(all.slice(0, 3)), 12],
      15,
      false,
    ],
    [
      "12 + a late page read at offset 9",
      (all) => [{ lines: all, total: 12 }, listed(all.slice(9)), 9],
      12,
      true,
    ],
    [
      "empty page keeps the same tail",
      (all) => [{ lines: all, total: 12 }, { ...listed([]), totalCount: 12 }, 12],
      12,
      true,
    ],
  ])("%s", async (_, given, want, same) => {
    // Arrange
    const [tail, page, offset] = given(await lines());
    // Act
    const got = appendLog(tail, page, offset);
    // Assert
    expect(got.lines).toHaveLength(want);
    if (same) {
      expect(got).toBe(tail);
    } else {
      expect(got.total).toBe(page.totalCount);
    }
  });
});

describe("TestLevelOf", () => {
  test.each<[string | undefined, LogLevel | undefined]>([
    ["info", "INFO"],
    ["INFO", "INFO"],
    ["warning", "WARN"],
    ["Warn", "WARN"],
    ["error", "ERROR"],
    ["debug", "DEBUG"],
    ["trace", "TRACE"],
    [undefined, undefined],
  ])("%s", (level, want) => {
    // Arrange
    const entry = line("m", level);
    // Act
    const got = levelOf(entry);
    // Assert
    expect(got).toBe(want);
  });
});

describe("TestFilterLog", () => {
  const all = [
    line("Pipeline found", "INFO"),
    line("resolving the project", "DEBUG"),
    line("pipeline not found yet", "WARNING"),
    line("no level"),
  ];
  test.each<[string, LogLevel | undefined, string, string[]]>([
    ["all, no query: every line, DEBUG included", undefined, "", all.map((l) => l.message ?? "")],
    ["INFO: DEBUG left out", "INFO", "", ["Pipeline found"]],
    ["DEBUG: only the debug line", "DEBUG", "", ["resolving the project"]],
    ["WARN from WARNING", "WARN", "", ["pipeline not found yet"]],
    ["query in any case", undefined, "PIPELINE", ["Pipeline found", "pipeline not found yet"]],
    ["level and query", "INFO", "pipeline", ["Pipeline found"]],
  ])("%s", (_, level, query, want) => {
    // Arrange
    // Act
    const got = filterLog(all, level, query);
    // Assert
    expect(got.map((l) => l.message)).toEqual(want);
  });
});

describe("TestLevelChips", () => {
  test.each<[string, () => Promise<LogEntry[]>, string[]]>([
    ["log.json", lines, ["All 12", "Debug 3", "Info 8", "Warn 1", "Error 0"]],
    [
      "a level outside the known ones gets its own chip",
      async () => [line("a", "trace"), line("b", "INFO"), line("c")],
      ["All 3", "Debug 0", "Info 1", "Warn 0", "Error 0", "Trace 1"],
    ],
  ])("%s", async (_, given, want) => {
    // Arrange
    const all = await given();
    // Act
    const got = levelChips(all);
    // Assert
    expect(got.map((c) => `${c.label} ${c.count}`)).toEqual(want);
  });
});
