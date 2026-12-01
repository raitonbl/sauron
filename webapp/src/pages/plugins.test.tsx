import { afterEach, describe, expect, test } from "bun:test";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { golden } from "../../tests/live";
import { createApiClient, type FetchFn } from "../api/client";
import { PluginsPage } from "./plugins";

async function opened(): Promise<void> {
  const body = await golden("plugin.json");
  const fetchFn: FetchFn = async () => new Response(JSON.stringify(body));
  render(<PluginsPage client={createApiClient(fetchFn)} />);
  await screen.findByText("4 plugins");
}

const cards = (): Element[] => [...document.querySelectorAll(".plugin-card")];

afterEach(cleanup);

describe("TestPlugins", () => {
  test.each<[string, string, number]>([
    ["no filter: every plugin", "", 4],
    ["filter maven: one card", "maven", 1],
    ["filter over the description", "versions", 1],
  ])("%s", async (_, query, want) => {
    // Arrange
    await opened();
    // Act
    fireEvent.change(screen.getByLabelText("Filter plugins"), { target: { value: query } });
    // Assert
    expect(cards()).toHaveLength(want);
    expect(screen.getByText(`${want} ${want === 1 ? "plugin" : "plugins"}`)).toBeDefined();
  });

  test.each<[string]>([["npm's settings open on demand, the token masked"]])("%s", async () => {
    // Arrange
    await opened();
    expect(screen.queryByText("https://registry.npmjs.org")).toBeNull();
    const toggle = screen.getByRole("button", { name: "Show settings of npm" });
    expect(toggle.getAttribute("aria-expanded")).toBe("false");
    // Act
    fireEvent.click(toggle);
    // Assert
    expect(toggle.getAttribute("aria-expanded")).toBe("true");
    expect(toggle.closest(".plugin-card")?.classList.contains("card-open")).toBe(true);
    expect(screen.getByText("https://registry.npmjs.org")).toBeDefined();
    expect(screen.getByRole("img", { name: "Hidden value" }).textContent).toBe("*****");
    expect(
      screen.getByText("Sensitive settings are masked and cannot be revealed here."),
    ).toBeDefined();
  });

  test.each<[string, string, string]>([
    ["helm has no settings", "helm", "No settings."],
    ["slack's list as chips", "slack-notify", "#releases"],
  ])("%s", async (_, name, text) => {
    // Arrange
    await opened();
    // Act
    fireEvent.click(screen.getByRole("button", { name: `Show settings of ${name}` }));
    // Assert
    expect(screen.getByText(text)).toBeDefined();
    expect(screen.queryByText("Sensitive settings are masked and cannot be revealed here.")).toBe(
      null,
    );
  });

  test.each<[string]>([["no description: said in its place, the alias stays in the title"]])(
    "%s",
    async () => {
      // Arrange
      // Act
      await opened();
      // Assert
      const card = screen.getByRole("heading", { name: "slack-notify" }).closest("li");
      expect(card?.querySelector(".plugin-card-description")?.textContent).toBe("No description");
      expect(card?.querySelector(".plugin-card-title .plugin-card-id")?.textContent).toBe("slack");
    },
  );

  test.each<[string]>([["the alias id shows only when it differs, the kind after the version"]])(
    "%s",
    async () => {
      // Arrange
      // Act
      await opened();
      // Assert
      expect(screen.getByText("slack")).toBeDefined();
      const pills = [...document.querySelectorAll(".pill")].map((p) => p.textContent);
      expect(pills).toEqual([
        "1.2.0",
        "package",
        "0.4.0",
        "package",
        "0.3.1",
        "package",
        "2.0.1",
        "notification",
      ]);
    },
  );
});
