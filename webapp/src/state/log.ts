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

// A level is its upper-case name; WARNING is read as WARN.
export type LogLevel = string;

export function levelOf(entry: LogEntry): LogLevel | undefined {
  const level = entry.level?.toUpperCase();
  return level === "WARNING" ? "WARN" : level;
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

// Always shown, in severity order; any other level the lines carry follows, in the order it first appears.
const KNOWN_LEVELS: readonly LogLevel[] = ["DEBUG", "INFO", "WARN", "ERROR"];

const labelOf = (level: LogLevel): string => level.charAt(0) + level.slice(1).toLowerCase();

export function levelChips(lines: readonly LogEntry[]): readonly LevelChip[] {
  const carried = lines.map(levelOf).filter((l): l is LogLevel => l !== undefined && l !== "");
  const levels = [...new Set([...KNOWN_LEVELS, ...carried])];
  return [
    { level: undefined, label: "All", count: lines.length },
    ...levels.map((level) => ({
      level,
      label: labelOf(level),
      count: filterLog(lines, level, "").length,
    })),
  ];
}
