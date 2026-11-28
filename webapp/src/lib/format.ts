import type { ScenarioCount, ScenarioState } from "../api/types";

const pad = (n: number): string => String(n).padStart(2, "0");

export function clock(ms: number, form: "hms" | "ms"): string {
  const total = Math.max(0, Math.floor(ms / 1000));
  const h = Math.floor(total / 3600);
  const m = Math.floor((total % 3600) / 60);
  const s = total % 60;
  if (form === "hms") {
    return `${pad(h)}:${pad(m)}:${pad(s)}`;
  }
  return h > 0 ? `${h}:${pad(m)}:${pad(s)}` : `${pad(m)}:${pad(s)}`;
}

export function elapsed(
  start: string | undefined,
  end: string | undefined,
  now: number,
): number | undefined {
  if (start === undefined) {
    return undefined;
  }
  return (end === undefined ? now : Date.parse(end)) - Date.parse(start);
}

export function span(ms: number): string {
  if (ms < 1000) {
    return `${Math.round(ms)} ms`;
  }
  if (ms < 60_000) {
    return `${(ms / 1000).toFixed(2)} s`;
  }
  const tenths = Math.round(ms / 100);
  const minutes = Math.floor(tenths / 600);
  const seconds = ((tenths % 600) / 10).toFixed(1).padStart(4, "0");
  return `${minutes}:${seconds}`;
}

function countList(count: ScenarioCount, order: readonly ScenarioState[]): string {
  return order
    .filter((state) => count[state] > 0)
    .map((state) => `${count[state]} ${state.toLowerCase()}`)
    .join(", ");
}

const TEXT_ORDER: readonly ScenarioState[] = [
  "RUNNING",
  "WAITING",
  "PASSED",
  "FAILED",
  "ERRORED",
  "SKIPPED",
  "CANCELLED",
];
const LABEL_ORDER: readonly ScenarioState[] = [
  "PASSED",
  "FAILED",
  "ERRORED",
  "CANCELLED",
  "SKIPPED",
  "RUNNING",
  "WAITING",
];

export function countsText(count: ScenarioCount): string {
  return countList(count, TEXT_ORDER);
}

export function countsLabel(count: ScenarioCount): string {
  return countList(count, LABEL_ORDER);
}

export function cancellingText(count: ScenarioCount): string {
  const parts: string[] = [];
  if (count.RUNNING > 0) {
    parts.push(`${count.RUNNING} still running`);
  }
  if (count.WAITING > 0) {
    parts.push(`${count.WAITING} will be cancelled`);
  }
  return parts.join(", ");
}

export function plural(n: number, one: string, many: string): string {
  return `${n} ${n === 1 ? one : many}`;
}

export function timeOfDay(iso: string): string {
  const d = new Date(iso);
  return `${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
}
