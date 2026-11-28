import { describe, expect, test } from "bun:test";
import { golden } from "../../tests/live";
import { decodeTrace } from "../api/decoders";
import type { Trace, TraceRequest } from "../api/types";
import { offsetPercent, requestsSummary, traceSummary } from "./trace";

const trace = async (): Promise<Trace> => decodeTrace(await golden("trace.json"));

const request = (status?: number): TraceRequest => ({
  method: "GET",
  duration: 10,
  ...(status === undefined ? {} : { status }),
});

describe("TestTraceSummary", () => {
  test.each<[string, (t: Trace) => Trace, string]>([
    // Four requests under steps and one outside any step.
    ["trace.json", (t) => t, "3 steps, 5 requests, 4:03.9 in total."],
    ["no duration", (t) => ({ ...t, duration: undefined }), "3 steps, 5 requests."],
    ["empty", () => ({}), "0 steps, 0 requests."],
  ])("%s", async (_, given, want) => {
    // Arrange
    const t = given(await trace());
    // Act
    const got = traceSummary(t);
    // Assert
    expect(got).toBe(want);
  });
});

describe("TestRequestsSummary", () => {
  test.each<[string, (t: Trace) => TraceRequest[], string]>([
    ["the step with three requests", (t) => t.step?.[2]?.request ?? [], "3 requests, 2 failed"],
    ["one request, none failed", () => [request(200)], "1 request"],
    ["no status counts as failed", () => [request(200), request()], "2 requests, 1 failed"],
    ["none", () => [], "No requests"],
  ])("%s", async (_, given, want) => {
    // Arrange
    const requests = given(await trace());
    // Act
    const got = requestsSummary(requests);
    // Assert
    expect(got).toBe(want);
  });
});

describe("TestOffsetPercent", () => {
  const t: Trace = { startDate: "2026-11-28T09:00:00Z", duration: 10_000 };
  test.each<[string, Trace, string, number, { left: number; width: number }]>([
    ["at the start, half its duration", t, "2026-11-28T09:00:00Z", 5000, { left: 0, width: 50 }],
    ["in the middle", t, "2026-11-28T09:00:05Z", 2500, { left: 50, width: 25 }],
    ["past the end is clamped", t, "2026-11-28T09:00:08Z", 5000, { left: 80, width: 20 }],
    ["trace without a start", {}, "2026-11-28T09:00:00Z", 5000, { left: 0, width: 0 }],
  ])("%s", (_, given, start, duration, want) => {
    // Arrange
    // Act
    const got = offsetPercent(given, start, duration);
    // Assert
    expect(got).toEqual(want);
  });
});
