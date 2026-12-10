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
    ["nothing matches: said in the list's place", "zzz", 0],
  ])("%s", async (_, query, want) => {
    // Arrange
    await opened();
    // Act
    fireEvent.change(screen.getByLabelText("Filter plugins"), { target: { value: query } });
    // Assert
    expect(cards()).toHaveLength(want);
    expect(screen.getByText(`${want} ${want === 1 ? "plugin" : "plugins"}`)).toBeDefined();
    expect(screen.queryByText("No plugin matches") === null).toBe(want > 0);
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
    expect(toggle.getAttribute("aria-label")).toBe("Hide settings of npm");
    expect(screen.getByRole("heading", { name: "Settings", level: 3 })).toBeDefined();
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

  test.each<[string]>([["no description: said in its place, no id beside the name"]])(
    "%s",
    async () => {
      // Arrange
      // Act
      await opened();
      // Assert
      const card = screen.getByRole("heading", { name: "slack-notify" }).closest("li");
      expect(card?.querySelector(".plugin-card-description")?.textContent).toBe("No description");
      expect(card?.querySelector(".plugin-card-title code")).toBeNull();
    },
  );

  test.each<[string]>([["no plugin id beside any name, the kind after the version"]])(
    "%s",
    async () => {
      // Arrange
      // Act
      await opened();
      // Assert
      expect(screen.queryByText("slack")).toBeNull();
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
