import type { Trace, TraceRequest, TraceStep } from "../api/types";
import { plural, span } from "./format";

const requestsOf = (trace: Trace): number =>
  (trace.request?.length ?? 0) +
  (trace.step ?? []).reduce((sum, step) => sum + (step.request?.length ?? 0), 0);

export function traceSummary(trace: Trace): string {
  const parts = [
    plural(trace.step?.length ?? 0, "step", "steps"),
    plural(requestsOf(trace), "request", "requests"),
  ];
  if (trace.duration !== undefined) {
    parts.push(`${span(trace.duration)} in total`);
  }
  return `${parts.join(", ")}.`;
}

export function isFailedRequest(request: TraceRequest): boolean {
  return request.status === undefined || request.status >= 400;
}

export function requestsSummary(requests: readonly TraceRequest[]): {
  all: string;
  failed: number;
} {
  return {
    all: requests.length === 0 ? "No requests" : plural(requests.length, "request", "requests"),
    failed: requests.filter(isFailedRequest).length,
  };
}

const clamp = (n: number): number => Math.min(100, Math.max(0, n));

// Where a bar sits on the trace's timeline, in percent of its duration.
export function offsetPercent(
  trace: Trace,
  startDate: string,
  duration: number,
): { left: number; width: number } {
  if (trace.startDate === undefined || trace.duration === undefined || trace.duration <= 0) {
    return { left: 0, width: 0 };
  }
  const left = clamp(
    ((Date.parse(startDate) - Date.parse(trace.startDate)) / trace.duration) * 100,
  );
  return { left, width: Math.min(100 - left, clamp((duration / trace.duration) * 100)) };
}

export function stepLabel(step: TraceStep): string {
  return step.text === undefined
    ? `Step ${step.index + 1}`
    : `${step.keyword ?? ""} ${step.text}`.trim();
}

export function requestLabel(request: TraceRequest): string {
  return ["HTTP", request.method, request.url].filter(Boolean).join(" ");
}
