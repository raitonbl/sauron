import { describe, expect, test } from "bun:test";
import { parseRoute, pathOf, type Route } from "./route";

describe("TestParseRoute", () => {
  test.each<[string, Route]>([
    ["/", { page: "home" }],
    ["/?tag=release", { page: "home", tag: "release" }],
    ["/new", { page: "new" }],
    ["/vocabulary", { page: "vocabulary" }],
    ["/vocabulary/types", { page: "vocabulary-types" }],
    ["/configuration", { page: "configuration" }],
    ["/plugins", { page: "plugins" }],
    ["/execution/01A", { page: "execution", executionId: "01A" }],
    ["/execution/01A/feature/01F", { page: "feature", executionId: "01A", featureId: "01F" }],
    ["/execution/01A/scenario/01S", { page: "scenario", executionId: "01A", scenarioId: "01S" }],
    ["/execution/01A/scenario/01S/logs", { page: "logs", executionId: "01A", scenarioId: "01S" }],
    [
      "/execution/01A/scenario/01S/traces",
      { page: "traces", executionId: "01A", scenarioId: "01S" },
    ],
    ["/execution/a%2Fb", { page: "execution", executionId: "a/b" }],
  ])("%s both ways", (path, route) => {
    // Arrange
    // Act
    const parsed = parseRoute(path);
    const printed = pathOf(route);
    // Assert
    expect(parsed).toEqual(route);
    expect(printed).toBe(path);
  });

  test.each<[string, Route]>([
    ["/execution/01A/", { page: "execution", executionId: "01A" }],
    ["/nope", { page: "not-found" }],
    ["/?tag=", { page: "home" }],
    ["/vocabulary?tag=release", { page: "vocabulary" }],
    ["/execution", { page: "not-found" }],
    ["/execution/01A/scenario", { page: "not-found" }],
    ["/execution/%E0%A4%A", { page: "not-found" }],
  ])("%s parses", (path, route) => {
    // Arrange
    // Act
    const parsed = parseRoute(path);
    // Assert
    expect(parsed).toEqual(route);
  });
});
