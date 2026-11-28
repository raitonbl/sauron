import { describe, expect, test } from "bun:test";
import { safeHref } from "./href";

describe("TestSafeHref", () => {
  test.each<[string | undefined, string | undefined]>([
    ["https://gitlab.example/x", "https://gitlab.example/x"],
    ["http://gitlab.example/x", "http://gitlab.example/x"],
    ["javascript:alert(1)", undefined],
    ["data:text/html,x", undefined],
    ["//evil.example", undefined],
    ["", undefined],
    [undefined, undefined],
  ])("%p → %p", (url, want) => {
    // Arrange
    // Act
    const got = safeHref(url);
    // Assert
    expect(got).toBe(want);
  });
});
