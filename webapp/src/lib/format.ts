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

// "" until it starts.
export function elapsedClock(
  start: string | undefined,
  end: string | undefined,
  now: number,
): string {
  const took = elapsed(start, end, now);
  return took === undefined ? "" : clock(took, "ms");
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
  "PENDING",
  "PASSED",
  "FAILED",
  "ERRORED",
  "SKIPPED",
  "CANCELLED",
];
export const COUNT_ORDER: readonly ScenarioState[] = [
  "PASSED",
  "FAILED",
  "ERRORED",
  "CANCELLED",
  "SKIPPED",
  "RUNNING",
  "PENDING",
];

export function countsText(count: ScenarioCount): string {
  return countList(count, TEXT_ORDER);
}

export function countsLabel(count: ScenarioCount): string {
  return countList(count, COUNT_ORDER);
}

export function cancellingText(count: ScenarioCount): string {
  const parts: string[] = [];
  if (count.RUNNING > 0) {
    parts.push(`${count.RUNNING} still running`);
  }
  if (count.PENDING > 0) {
    parts.push(`${count.PENDING} will be skipped`);
  }
  return parts.join(", ");
}

export function plural(n: number, one: string, many: string): string {
  return `${n} ${n === 1 ? one : many}`;
}

// The date in UTC, so that every viewer reads the same day.
export function dateOf(iso: string): string {
  return new Date(iso).toISOString().slice(0, 10);
}

export function timeOfDay(iso: string): string {
  const d = new Date(iso);
  return `${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
}

// How long ago, in the coarsest unit that is not zero; a time in the future is "just now".
export function ago(iso: string, now: number): string {
  const minutes = Math.floor((now - Date.parse(iso)) / 60_000);
  if (minutes < 1) {
    return "just now";
  }
  if (minutes < 60) {
    return `${plural(minutes, "minute", "minutes")} ago`;
  }
  const hours = Math.floor(minutes / 60);
  if (hours < 24) {
    return `${plural(hours, "hour", "hours")} ago`;
  }
  const days = Math.floor(hours / 24);
  return days === 1 ? "yesterday" : `${days} days ago`;
}

// A Go duration such as 72h0m0s as days or hours when it is whole ones; any other is kept as written.
export function durationText(duration: string): string {
  const whole = /^(\d+)h0m0s$/.exec(duration);
  const hours = whole?.[1] === undefined ? 0 : Number(whole[1]);
  if (hours === 0) {
    return duration;
  }
  return hours % 24 === 0 ? plural(hours / 24, "day", "days") : plural(hours, "hour", "hours");
}
