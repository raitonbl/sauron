import type { ParameterSchema, ProjectParameter } from "../api/types";

const INTEGER = /^-?\d+$/;
const NUMBER = /^-?\d+(?:\.\d+)?$/;
const INT64 = 2n ** 63n;
const EXPONENT = /^(-?)(\d)(?:\.(\d+))?e([+-]\d+)$/;

// A value as the server writes it: a number in plain decimal, never in exponent form, as Go's
// strconv.FormatFloat(v, 'f', -1, 64) does.
export function parameterText(v: string | number | boolean): string {
  const m = typeof v === "number" ? EXPONENT.exec(String(v)) : null;
  if (m === null) {
    return String(v);
  }
  const [, sign, first, rest = "", exponent] = m;
  const digits = first + rest;
  const point = 1 + Number(exponent);
  if (point <= 0) {
    return `${sign}0.${"0".repeat(-point)}${digits}`;
  }
  return `${sign}${digits}${"0".repeat(point - digits.length)}`;
}

function enumError(schema: ParameterSchema, v: string | number | boolean): string | undefined {
  return schema.enum === undefined || schema.enum.includes(v)
    ? undefined
    : `not one of ${schema.enum.map(parameterText).join(", ")}`;
}

function stringError(schema: ParameterSchema, s: string): string | undefined {
  const length = [...s].length;
  const { minLength, maxLength } = schema;
  if (minLength !== undefined && length < minLength) {
    return `shorter than ${minLength} characters`;
  }
  if (maxLength !== undefined && length > maxLength) {
    return `longer than ${maxLength} characters`;
  }
  return undefined;
}

function boundError(schema: ParameterSchema, n: number): string | undefined {
  const { minimum, maximum, exclusiveMinimum, exclusiveMaximum } = schema;
  if (minimum !== undefined && n < minimum) {
    return `less than ${parameterText(minimum)}`;
  }
  if (maximum !== undefined && n > maximum) {
    return `greater than ${parameterText(maximum)}`;
  }
  if (exclusiveMinimum !== undefined && n <= exclusiveMinimum) {
    return `not greater than ${parameterText(exclusiveMinimum)}`;
  }
  if (exclusiveMaximum !== undefined && n >= exclusiveMaximum) {
    return `not less than ${parameterText(exclusiveMaximum)}`;
  }
  return undefined;
}

// Why the server refuses text as a value of schema, in its words, or undefined when it takes it.
// The pattern is left to the server: a backtracking engine risks ReDoS and reads . and \s unlike RE2.
// shortcut: a value beyond 2^53 compares rounded, where the server compares it exactly; it still decides.
export function schemaValueError(schema: ParameterSchema, text: string): string | undefined {
  switch (schema.type) {
    case "string":
      return enumError(schema, text) ?? stringError(schema, text);
    case "boolean":
      return text === "true" || text === "false"
        ? enumError(schema, text === "true")
        : "not a boolean";
    case "integer":
      if (!INTEGER.test(text) || BigInt(text) >= INT64 || BigInt(text) < -INT64) {
        return "not an integer";
      }
      return enumError(schema, Number(text)) ?? boundError(schema, Number(text));
    case "number": {
      const n = Number(text);
      if (!NUMBER.test(text) || !Number.isFinite(n)) {
        return "not a number";
      }
      return enumError(schema, n) ?? boundError(schema, n);
    }
  }
}

// What a parameter with no value says: what to do, then why nothing else fills it.
export function missingValueError(name: string): string {
  return `Give ${name} a value to continue. No shared value sets it.`;
}

// A blank value takes the parameter's default, as the server does.
export function parameterValueError(p: ProjectParameter, value: string): string | undefined {
  const text = value.trim() === "" ? (p.default ?? "") : value;
  return text.trim() === "" ? missingValueError(p.name) : schemaValueError(p.schema, text);
}
