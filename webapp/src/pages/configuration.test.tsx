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
        expect(masked.textContent).toBe("****");
      }
      expect(screen.getByText("Most scenarios at once")).toBeDefined();
      expect(screen.getByText("10, the limit for this machine")).toBeDefined();
      expect(screen.getByText("Names only. Their values are never shown.")).toBeDefined();
      expect(screen.getByText("PATH, HOME")).toBeDefined();
      expect(screen.getByText("Cleanup after a scenario")).toBeDefined();
    },
  );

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
});
