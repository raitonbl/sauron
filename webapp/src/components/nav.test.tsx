import { afterEach, describe, expect, test } from "bun:test";
import { cleanup, render, screen } from "@testing-library/react";
import type { Route } from "../lib/route";
import { Nav } from "./nav";

afterEach(cleanup);

const LABELS = ["Home", "Vocabulary", "Configuration", "Plugins"];

describe("TestNav", () => {
  test.each<[string, Route, Record<string, string | null>]>([
    ["home: Home is the page", { page: "home" }, { Home: "page" }],
    [
      "execution: Home's section, not its page",
      { page: "execution", executionId: "e" },
      { Home: "true" },
    ],
    [
      "a project's tab: Home's section",
      { page: "project", name: "cli", tab: "files" },
      { Home: "true" },
    ],
    ["running a project: Home's section", { page: "run", name: "cli" }, { Home: "true" }],
    ["adding a project: Home's section", { page: "add-project" }, { Home: "true" }],
    [
      "logs: Home's section, not its page",
      { page: "logs", executionId: "e", scenarioId: "s" },
      { Home: "true" },
    ],
    [
      "vocabulary types: Vocabulary's section",
      { page: "vocabulary-types" },
      { Vocabulary: "true" },
    ],
    ["plugins: Plugins is the page", { page: "plugins" }, { Plugins: "page" }],
    ["not found: nothing current", { page: "not-found" }, {}],
  ])("%s", (_, route, want) => {
    // Arrange
    // Act
    render(<Nav route={route} />);
    // Assert
    const got = Object.fromEntries(
      LABELS.map((name) => [name, screen.getByRole("link", { name }).getAttribute("aria-current")]),
    );
    expect(got).toEqual(Object.fromEntries(LABELS.map((name) => [name, want[name] ?? null])));
  });
});
