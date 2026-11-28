import type { Listed } from "../api/client";
import type { LogEntry } from "../api/types";

export interface LogTail {
  lines: readonly LogEntry[];
  total: number;
}

export const EMPTY_TAIL: LogTail = { lines: [], total: 0 };

// A page read at another offset than the lines held is a late answer: applying it would repeat
// or skip lines.
export function appendLog(tail: LogTail, page: Listed<LogEntry>, offset: number): LogTail {
  if (offset !== tail.lines.length) {
    return tail;
  }
  return { lines: [...tail.lines, ...page.items], total: page.totalCount };
}

export type LogLevel = "INFO" | "WARN" | "ERROR";

const LEVEL_NAMES: Readonly<Record<string, LogLevel>> = {
  INFO: "INFO",
  WARN: "WARN",
  WARNING: "WARN",
  ERROR: "ERROR",
};

export function levelOf(entry: LogEntry): LogLevel | undefined {
  return entry.level === undefined ? undefined : LEVEL_NAMES[entry.level.toUpperCase()];
}

export function filterLog(
  lines: readonly LogEntry[],
  level: LogLevel | undefined,
  query: string,
): LogEntry[] {
  const needle = query.trim().toLowerCase();
  return lines.filter(
    (line) =>
      (level === undefined || levelOf(line) === level) &&
      (needle === "" || (line.message ?? "").toLowerCase().includes(needle)),
  );
}

export interface LevelChip {
  level: LogLevel | undefined;
  label: string;
  count: number;
}

const CHIPS: readonly [LogLevel, string][] = [
  ["INFO", "Info"],
  ["WARN", "Warn"],
  ["ERROR", "Error"],
];

export function levelChips(lines: readonly LogEntry[]): readonly LevelChip[] {
  return [
    { level: undefined, label: "All", count: lines.length },
    ...CHIPS.map(([level, label]) => ({
      level,
      label,
      count: filterLog(lines, level, "").length,
    })),
  ];
}
