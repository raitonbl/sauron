import { afterEach, describe, expect, test } from "bun:test";
import { cleanup, render, screen } from "@testing-library/react";
import { golden } from "../../tests/live";
import { createApiClient, type FetchFn } from "../api/client";
import { arr } from "../api/decode";
import { decodeEntry, decodeInfo } from "../api/decoders";
import { ConfigurationPage } from "./configuration";

// The real client and decoder over a fake fetch, so a value the decoder must drop is really sent.
async function opened(body: unknown): Promise<void> {
  const fetchFn: FetchFn = async () => new Response(JSON.stringify(body));
  const info = decodeInfo(await golden("info.json"));
  render(<ConfigurationPage client={createApiClient(fetchFn)} info={info} />);
  await screen.findAllByRole("heading", { level: 2 });
}

afterEach(cleanup);

describe("TestConfiguration", () => {
  test.each<[string]>([["configuration.json: tokens masked, concurrency shown"]])(
    "%s",
    async () => {
      // Arrange
      const body = await golden("configuration.json");
      const sensitive = arr(decodeEntry)(body).filter((e) => e.sensitive === true);
      // Act
      await opened(body);
      // Assert
      expect(screen.getAllByRole("img", { name: "Hidden value" })).toHaveLength(sensitive.length);
      for (const masked of screen.getAllByRole("img", { name: "Hidden value" })) {
        expect(masked.textContent).toBe("*****");
      }
      expect(screen.getByText("Most scenarios at once")).toBeDefined();
      expect(screen.getByText(", the limit for this machine").previousSibling?.textContent).toBe(
        "10",
      );
      expect(screen.getByText("Names only. Their values are never shown.")).toBeDefined();
      const chips = [...document.querySelectorAll(".entry-chip")].map((c) => c.textContent);
      expect(chips).toEqual(["PATH", "HOME"]);
      expect(screen.getByText("Cleanup after a scenario")).toBeDefined();
      expect(screen.getByText("ON")).toBeDefined();
      expect(screen.getByText("64 KiB")).toBeDefined();
    },
  );

  test.each<[string]>([
    [
      "the Storage section: home read-only, how many executions are kept and for how long in one row",
    ],
  ])("%s", async () => {
    // Arrange
    const body = await golden("configuration.json");

    // Act
    await opened(body);

    // Assert
    const rows = [...document.querySelectorAll(".configuration-row")].map((r) => r.textContent);
    expect(rows).toContain(
      "Home directory/home/dev/.sauronSet by SAURON_HOME. Every project, local or Git, is a folder in its projects folder; executions and their reports are kept beside them.",
    );
    expect(rows).toContain(
      "Executions kept10For each project, and none older than 3 days after it finished. The oldest is removed first.",
    );
    // The age is said in the note of the count, not in a row of its own.
    expect(rows.some((r) => r?.startsWith("Kept for"))).toBe(false);
    expect(screen.queryByText("Work directory")).toBeNull();
  });

  test.each<[string]>([["a sensitive entry with a value never shows it"]])("%s", async () => {
    // Arrange
    const body = [
      { key: "repository.token", sensitive: true, value: "s3cret" },
      { key: "repository.url", value: "https://gitlab.example/acme/app" },
    ];
    // Act
    await opened(body);
    // Assert
    expect(document.body.innerHTML.includes("s3cret")).toBe(false);
    expect(screen.getByRole("img", { name: "Hidden value" })).toBeDefined();
  });

  test.each<[string]>([["an unknown key is still drawn"]])("%s", async () => {
    // Arrange
    const body = [{ key: "something.new", value: "x" }];
    // Act
    await opened(body);
    // Assert
    expect(screen.getByRole("heading", { name: "Other" })).toBeDefined();
    expect(screen.getByText("Something new")).toBeDefined();
  });

  test.each<[string]>([["kinds and the engine's name come from info"]])("%s", async () => {
    // Arrange
    const body = [{ key: "repository.url", value: "https://gitlab.example/acme/app" }];
    // Act
    await opened(body);
    // Assert
    const rows = [...document.querySelectorAll(".configuration-row")].map((r) => r.textContent);
    expect(rows.slice(0, 2)).toEqual(["Kindgitlab", "URLhttps://gitlab.example/acme/app"]);
    expect(rows).toContain("Namegitlab-ci");
  });

  test.each<[string]>([["registries are their own section, one card each"]])("%s", async () => {
    // Arrange
    const body = [
      { key: "registries.maven.server", value: "https://repo.maven.apache.org" },
      { key: "registries.npm.pull_wait", value: "30s" },
    ];
    // Act
    await opened(body);
    // Assert
    expect(screen.getByRole("heading", { level: 2, name: "Package registries" })).toBeDefined();
    const cards = screen.getAllByRole("heading", { level: 3 }).map((h) => h.textContent);
    expect(cards).toEqual(["Maven", "npm"]);
    expect(screen.getByText("Server")).toBeDefined();
    expect(screen.getByText("Pull wait")).toBeDefined();
  });
});
