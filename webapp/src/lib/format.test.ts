import { describe, expect, test } from "bun:test";
import type { ScenarioCount } from "../api/types";
import {
  ago,
  cancellingText,
  clock,
  countsLabel,
  countsText,
  dateOf,
  durationText,
  elapsed,
  elapsedClock,
  plural,
  span,
  timeOfDay,
} from "./format";

const ZERO: ScenarioCount = {
  PENDING: 0,
  RUNNING: 0,
  PASSED: 0,
  FAILED: 0,
  ERRORED: 0,
  SKIPPED: 0,
  CANCELLED: 0,
};

describe("TestClock", () => {
  test.each<{ ms: number; form: "hms" | "ms"; want: string }>([
    { ms: 872000, form: "hms", want: "00:14:32" },
    { ms: 161000, form: "ms", want: "02:41" },
    { ms: 3761000, form: "ms", want: "1:02:41" },
    { ms: 0, form: "ms", want: "00:00" },
    { ms: 999, form: "hms", want: "00:00:00" },
  ])("$ms $form", ({ ms, form, want }) => {
    // Arrange (in the row)

    // Act
    const got = clock(ms, form);

    // Assert
    expect(got).toBe(want);
  });
});

describe("TestSpan", () => {
  test.each([
    { ms: 892, want: "892 ms" },
    { ms: 1540, want: "1.54 s" },
    { ms: 15460, want: "15.46 s" },
    { ms: 167600, want: "2:47.6" },
    { ms: 243900, want: "4:03.9" },
  ])("$ms", ({ ms, want }) => {
    // Arrange (in the row)

    // Act
    const got = span(ms);

    // Assert
    expect(got).toBe(want);
  });
});

describe("TestCountsText", () => {
  const mixed: ScenarioCount = { ...ZERO, RUNNING: 3, PENDING: 8, PASSED: 14, FAILED: 2 };

  test.each<{
    name: string;
    format: (c: ScenarioCount) => string;
    count: ScenarioCount;
    want: string;
  }>([
    {
      name: "countsText: running first",
      format: countsText,
      count: mixed,
      want: "3 running, 8 pending, 14 passed, 2 failed",
    },
    {
      name: "countsLabel: passed first",
      format: countsLabel,
      count: mixed,
      want: "14 passed, 2 failed, 3 running, 8 pending",
    },
    {
      name: "countsLabel: every state in order",
      format: countsLabel,
      count: { PENDING: 7, RUNNING: 6, PASSED: 1, FAILED: 2, ERRORED: 3, SKIPPED: 5, CANCELLED: 4 },
      want: "1 passed, 2 failed, 3 errored, 4 cancelled, 5 skipped, 6 running, 7 pending",
    },
    {
      name: "cancellingText",
      format: cancellingText,
      count: { ...ZERO, RUNNING: 1, PENDING: 3, PASSED: 4 },
      want: "1 still running, 3 will be skipped",
    },
    {
      name: "cancellingText: nothing running",
      format: cancellingText,
      count: { ...ZERO, PENDING: 3 },
      want: "3 will be skipped",
    },
    { name: "countsText: all zero", format: countsText, count: ZERO, want: "" },
    { name: "countsLabel: all zero", format: countsLabel, count: ZERO, want: "" },
    { name: "cancellingText: all zero", format: cancellingText, count: ZERO, want: "" },
  ])("$name", ({ format, count, want }) => {
    // Arrange (in the row)

    // Act
    const got = format(count);

    // Assert
    expect(got).toBe(want);
  });
});

describe("TestElapsed", () => {
  const now = Date.parse("2026-11-28T09:10:00Z");

  test.each<{ name: string; start?: string; end?: string; want: number | undefined }>([
    { name: "no start", want: undefined },
    { name: "no start, an end", end: "2026-11-28T09:05:00Z", want: undefined },
    { name: "start without end: until now", start: "2026-11-28T09:00:00Z", want: 600_000 },
    {
      name: "start and end: whatever now",
      start: "2026-11-28T09:00:00Z",
      end: "2026-11-28T09:00:02.500Z",
      want: 2_500,
    },
  ])("$name", ({ start, end, want }) => {
    // Arrange (in the row)

    // Act
    const got = elapsed(start, end, now);

    // Assert
    expect(got).toBe(want);
  });
});

describe("TestElapsedClock", () => {
  const now = Date.parse("2026-11-28T09:10:00Z");

  test.each<{ name: string; start?: string; end?: string; want: string }>([
    { name: "no start: nothing", want: "" },
    { name: "start without end: until now", start: "2026-11-28T09:00:00Z", want: "10:00" },
    {
      name: "start and end",
      start: "2026-11-28T09:00:00Z",
      end: "2026-11-28T09:00:02.500Z",
      want: "00:02",
    },
  ])("$name", ({ start, end, want }) => {
    // Arrange (in the row)

    // Act
    const got = elapsedClock(start, end, now);

    // Assert
    expect(got).toBe(want);
  });
});

describe("TestPlural", () => {
  test.each([
    { n: 0, want: "0 files" },
    { n: 1, want: "1 file" },
    { n: 5, want: "5 files" },
  ])("$n", ({ n, want }) => {
    // Arrange (in the row)

    // Act
    const got = plural(n, "file", "files");

    // Assert
    expect(got).toBe(want);
  });
});

describe("TestTimeOfDay", () => {
  test.each([
    { local: new Date(2026, 10, 28, 22, 39, 15), want: "22:39:15" },
    { local: new Date(2026, 10, 28, 7, 5, 9), want: "07:05:09" },
  ])("$want", ({ local, want }) => {
    // Arrange
    const iso = local.toISOString();

    // Act
    const got = timeOfDay(iso);

    // Assert
    expect(got).toBe(want);
  });
});

describe("TestAgo", () => {
  const now = Date.parse("2026-12-02T12:00:00Z");
  test.each([
    { iso: "2026-12-02T11:59:40Z", want: "just now" },
    { iso: "2026-12-02T11:59:00Z", want: "1 minute ago" },
    { iso: "2026-12-02T11:15:00Z", want: "45 minutes ago" },
    { iso: "2026-12-02T10:00:00Z", want: "2 hours ago" },
    { iso: "2026-12-01T09:00:00Z", want: "yesterday" },
    { iso: "2026-11-29T12:00:00Z", want: "3 days ago" },
    { iso: "2026-12-02T12:05:00Z", want: "just now" },
  ])("$iso", ({ iso, want }) => {
    // Arrange (in the row)

    // Act
    const got = ago(iso, now);

    // Assert
    expect(got).toBe(want);
  });
});

describe("TestDurationText", () => {
  test.each([
    { given: "72h0m0s", want: "3 days" },
    { given: "24h0m0s", want: "1 day" },
    { given: "6h0m0s", want: "6 hours" },
    { given: "1h30m0s", want: "1h30m0s" },
    { given: "soon", want: "soon" },
  ])("$given", ({ given, want }) => {
    // Arrange (in the row)

    // Act
    const got = durationText(given);

    // Assert
    expect(got).toBe(want);
  });
});

describe("TestDateOf", () => {
  test.each([
    { name: "the UTC date of the instant", iso: "2026-11-20T10:15:00Z", want: "2026-11-20" },
    { name: "an offset is converted to UTC", iso: "2026-11-20T23:30:00-02:00", want: "2026-11-21" },
  ])("$name", ({ iso, want }) => {
    // Arrange (in the row)

    // Act
    const got = dateOf(iso);

    // Assert
    expect(got).toBe(want);
  });
});
