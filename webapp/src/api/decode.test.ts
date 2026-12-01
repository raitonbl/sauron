import { describe, expect, test } from "bun:test";
import { arr, bool, DecodeError, num, obj, oneOf, opt, raw, rec, str } from "./decode";

describe("TestDecode", () => {
  test.each([
    {
      name: "obj drops unknown keys",
      run: (): unknown => obj({ a: num })({ a: 1, b: "x" }),
      want: { a: 1 },
    },
    {
      name: "opt leaves the key unset",
      run: (): unknown => obj({ a: num, b: opt(str) })({ a: 1 }),
      want: { a: 1 },
    },
    {
      name: "opt keeps a present value",
      run: (): unknown => obj({ b: opt(str) })({ b: "x" }),
      want: { b: "x" },
    },
    {
      name: "arr decodes every item",
      run: (): unknown => arr(bool)([true, false]),
      want: [true, false],
    },
    {
      name: "rec decodes every value",
      run: (): unknown => rec(str)({ a: "x", b: "y" }),
      want: { a: "x", b: "y" },
    },
    {
      name: "raw passes any value through",
      run: (): unknown => raw({ a: [1, "x"] }),
      want: { a: [1, "x"] },
    },
    {
      name: "oneOf accepts one of its words",
      run: (): unknown => oneOf("OK", "INVALID")("OK"),
      want: "OK",
    },
  ])("$name", ({ run, want }) => {
    // Arrange (in the row)

    // Act
    const got = run();

    // Assert
    expect(got).toEqual(want);
  });

  test.each([
    {
      name: "wrong type throws with the path",
      run: (): unknown => obj({ a: num })({ a: "x" }, "info"),
      want: "info.a: expected number",
    },
    {
      name: "oneOf refuses another word",
      run: (): unknown => oneOf("OK", "INVALID")("ok", "validation.state"),
      want: 'validation.state: expected one of "OK", "INVALID"',
    },
    {
      name: "arr names the index",
      run: (): unknown => arr(str)(["a", 1], "list"),
      want: "list[1]: expected string",
    },
    {
      name: "rec names the key",
      run: (): unknown => rec(num)({ x: true }, "count"),
      want: "count.x: expected number",
    },
    {
      name: "obj refuses an array",
      run: (): unknown => obj({ a: num })([1], "info"),
      want: "info: expected object",
    },
    {
      name: "obj refuses null",
      run: (): unknown => obj({ a: num })(null, "info"),
      want: "info: expected object",
    },
    {
      name: "a missing required key throws",
      run: (): unknown => obj({ a: num })({}, "info"),
      want: "info.a: expected number",
    },
    {
      name: "num refuses NaN",
      run: (): unknown => num(Number.NaN, "n"),
      want: "n: expected number",
    },
  ])("$name", ({ run, want }) => {
    // Arrange (in the row)

    // Act
    const act = (): unknown => run();

    // Assert
    expect(act).toThrow(DecodeError);
    expect(act).toThrow(want);
  });
});
