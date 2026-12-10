import { afterEach, describe, expect, test } from "bun:test";
import { cleanup, render, screen } from "@testing-library/react";
import type { ProjectTab } from "../lib/route";
import { Tabs } from "./tabs";

afterEach(cleanup);

describe("TestTabs", () => {
  test.each<[ProjectTab, string]>([
    ["executions", "Executions"],
    ["files", "Files"],
  ])("%s: only %s is the page", (open, current) => {
    // Arrange
    const tabs = (["executions", "files"] as const).map((tab) => ({
      label: tab === "executions" ? "Executions" : "Files",
      to: { page: "project", name: "cli", tab } as const,
      current: tab === open,
    }));
    // Act
    render(<Tabs label="Project sections" tabs={tabs} />);
    // Assert
    const links = screen.getAllByRole("link");
    expect(screen.getByRole("navigation", { name: "Project sections" })).toBeDefined();
    expect(links.map((l) => l.getAttribute("href"))).toEqual([
      "/project/cli",
      "/project/cli/files",
    ]);
    expect(
      links.filter((l) => l.getAttribute("aria-current") === "page").map((l) => l.textContent),
    ).toEqual([current]);
  });
});
