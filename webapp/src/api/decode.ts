// A decoder narrows unknown into T or throws a DecodeError naming the path of the bad value.
export type Decoder<T> = (value: unknown, path?: string) => T;

export type Shape<T> = { [K in keyof T]-?: Decoder<T[K]> };

export class DecodeError extends Error {
  override name = "DecodeError";
}

const ROOT = "value";

function fail(path: string, expected: string): never {
  throw new DecodeError(`${path}: expected ${expected}`);
}

function isObject(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

export const str: Decoder<string> = (value, path = ROOT) =>
  typeof value === "string" ? value : fail(path, "string");

export const num: Decoder<number> = (value, path = ROOT) =>
  typeof value === "number" && Number.isFinite(value) ? value : fail(path, "number");

export const bool: Decoder<boolean> = (value, path = ROOT) =>
  typeof value === "boolean" ? value : fail(path, "boolean");

// For values the UI shows as they are (JSON Schemas, log fields).
export const raw: Decoder<unknown> = (value) => value;

// Keyed by the union, so the compiler rejects a missing or an unknown member, which a list would not.
export const members = <T extends string>(set: Record<T, true>): T[] => Object.keys(set) as T[]; // the keys of set, typed by its parameter

export function oneOf<T extends string>(...values: readonly T[]): Decoder<T> {
  const words: readonly string[] = values;
  return (value, path = ROOT) =>
    typeof value === "string" && words.includes(value)
      ? (value as T) // a member of values, checked above
      : fail(path, `one of ${values.map((v) => JSON.stringify(v)).join(", ")}`);
}

export function arr<T>(item: Decoder<T>): Decoder<T[]> {
  return (value, path = ROOT) =>
    Array.isArray(value) ? value.map((v, i) => item(v, `${path}[${i}]`)) : fail(path, "array");
}

export function rec<T>(item: Decoder<T>): Decoder<Record<string, T>> {
  return (value, path = ROOT) => {
    if (!isObject(value)) {
      return fail(path, "object");
    }
    const out: Record<string, T> = {};
    for (const [key, v] of Object.entries(value)) {
      out[key] = item(v, `${path}.${key}`);
    }
    return out;
  };
}

// Keys the shape does not name are dropped; a key whose decoder answers undefined is not set.
export function obj<T>(shape: Shape<T>): Decoder<T> {
  return (value, path = ROOT) => {
    if (!isObject(value)) {
      return fail(path, "object");
    }
    const out: Record<string, unknown> = {};
    for (const [key, decode] of Object.entries<Decoder<unknown>>(shape)) {
      const decoded = decode(value[key], `${path}.${key}`);
      if (decoded !== undefined) {
        out[key] = decoded;
      }
    }
    return out as T; // every key of T was decoded by its own decoder above
  };
}

export function opt<T>(decode: Decoder<T>): Decoder<T | undefined> {
  return (value, path = ROOT) => (value === undefined ? undefined : decode(value, path));
}
