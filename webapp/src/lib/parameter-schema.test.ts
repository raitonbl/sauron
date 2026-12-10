import { describe, expect, test } from "bun:test";
import { join } from "node:path";
import { arr, obj, raw, str } from "../api/decode";
import { decodeProjectParameter } from "../api/decoders";
import type { ProjectParameter } from "../api/types";
import { parameterText, parameterValueError, schemaValueError } from "./parameter-schema";

// The CLI's own table: a message or rule that drifts from the server's fails here.
const TABLE = join(
  import.meta.dir,
  "../../../cli/internal/execution/integration/runtime/testdata/parameter-values.yaml",
);

const table = arr(obj({ name: str, schema: raw, value: str, error: str }))(
  Bun.YAML.parse(await Bun.file(TABLE).text()),
).map((r): [string, ProjectParameter, string, string] => [
  r.name,
  decodeProjectParameter({ name: "p", numberOfScenarios: 1, schema: r.schema }),
  r.value,
  r.error,
]);
// The pattern is the server's alone.
const checked = table.filter(([, p]) => p.schema.pattern === undefined);
const patterned = table.filter(([, p]) => p.schema.pattern !== undefined);

describe("TestSchemaValueError", () => {
  test.skip.each(patterned)("%s", () => {});

  test.each(checked)("%s", (_, parameter, value, want) => {
    // Arrange
    // Act
    const got = schemaValueError(parameter.schema, value);
    // Assert
    expect(got ?? "").toBe(want);
  });
});

describe("TestParameterValueError", () => {
  test.each<[string, ProjectParameter, string, string | undefined]>([
    [
      "blank with no default: told to give one",
      { name: "p", numberOfScenarios: 1, schema: { type: "string" } },
      "  ",
      "Give p a value to continue. No shared value sets it.",
    ],
    [
      "blank takes its default",
      { name: "p", numberOfScenarios: 1, schema: { type: "integer" }, default: "3" },
      "",
      undefined,
    ],
    [
      "a default its schema refuses is reported",
      { name: "p", numberOfScenarios: 1, schema: { type: "integer", maximum: 2 }, default: "3" },
      "",
      "greater than 2",
    ],
    [
      "a given value wins over the default",
      { name: "p", numberOfScenarios: 1, schema: { type: "integer" }, default: "3" },
      "x",
      "not an integer",
    ],
    [
      "a pattern is left to the server",
      { name: "p", numberOfScenarios: 1, schema: { type: "string", pattern: "^[0-9]+$" } },
      "x",
      undefined,
    ],
    [
      "an integer beyond 64 bits is not an integer",
      { name: "p", numberOfScenarios: 1, schema: { type: "integer" } },
      "9223372036854775808",
      "not an integer",
    ],
    [
      "a small bound is written in plain decimal",
      { name: "p", numberOfScenarios: 1, schema: { type: "number", minimum: 0.00001 } },
      "0",
      "less than 0.00001",
    ],
    [
      "a large bound is written in plain decimal",
      { name: "p", numberOfScenarios: 1, schema: { type: "integer", maximum: 1000000 } },
      "1000001",
      "greater than 1000000",
    ],
    [
      "an enum of numbers is written in plain decimal",
      { name: "p", numberOfScenarios: 1, schema: { type: "number", enum: [1e21, 1e-7] } },
      "2",
      "not one of 1000000000000000000000, 0.0000001",
    ],
    [
      "a blank takes a default written in plain decimal",
      { name: "p", numberOfScenarios: 1, schema: { type: "number" }, default: "1000000" },
      "",
      undefined,
    ],
  ])("%s", (_, parameter, value, want) => {
    // Arrange
    // Act
    const got = parameterValueError(parameter, value);
    // Assert
    expect(got).toBe(want);
  });
});

describe("TestParameterText", () => {
  test.each<[string, string | number | boolean, string]>([
    ["text as is", "1e3", "1e3"],
    ["a boolean", true, "true"],
    ["an integer", -42, "-42"],
    ["a fraction", 0.75, "0.75"],
    ["a million", 1000000, "1000000"],
    ["0.00001 Go would write in exponent form", 0.00001, "0.00001"],
    ["below 1e-6, JavaScript's exponent form", -1.5e-7, "-0.00000015"],
    ["from 1e21, JavaScript's exponent form", 1.25e22, "12500000000000000000000"],
  ])("%s", (_, value, want) => {
    // Arrange
    // Act
    const got = parameterText(value);
    // Assert
    expect(got).toBe(want);
  });
});
