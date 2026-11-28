import { afterEach, beforeEach, describe, expect, test } from "bun:test";
import { join } from "node:path";
import { cleanup, render, screen } from "@testing-library/react";
import { type ApiClient, ApiError } from "./api/client";
import { decodeApiErrorBody, decodeInfo } from "./api/decoders";
import type { Info } from "./api/types";
import { App } from "./app";

const GOLDEN = join(import.meta.dir, "../../cli/internal/server/rest/testdata/golden");

const golden = (name: string): Promise<unknown> => Bun.file(join(GOLDEN, name)).json();

function clientWith(getInfo: () => Promise<Info>): ApiClient {
  // getInfo is read before a page renders; Home's list never answers here.
  return { getInfo, listExecutions: () => new Promise(() => {}) } as unknown as ApiClient;
}

// happy-dom has no EventSource; Home opens one.
class SilentSource {
  readyState = 1;
  addEventListener(): void {}
  close(): void {}
}

const original = globalThis.EventSource;

beforeEach(() => {
  globalThis.EventSource = SilentSource as unknown as typeof EventSource;
  window.history.replaceState(null, "", "/");
});

afterEach(() => {
  cleanup();
  globalThis.EventSource = original;
});

describe("TestApp", () => {
  test.each<[string, () => Promise<Info>, (page: typeof screen) => Promise<void>]>([
    [
      "info pending: Starting…",
      () => new Promise<Info>(() => {}),
      async (page) => {
        expect(await page.findByText("Starting…")).toBeDefined();
      },
    ],
    [
      "info answers 401: the session has ended",
      async () => {
        throw new ApiError(401, decodeApiErrorBody(await golden("error/UNAUTHENTICATED.json")));
      },
      async (page) => {
        expect(await page.findByText(/This session has ended/)).toBeDefined();
      },
    ],
    [
      "info fails otherwise: not answering, with Retry",
      async () => {
        throw new TypeError("Failed to fetch");
      },
      async (page) => {
        expect(await page.findByText("Sauron is not answering.")).toBeDefined();
        expect(page.getByRole("button", { name: "Retry" })).toBeDefined();
      },
    ],
    [
      "info answers: version pill and Home current",
      async () => decodeInfo(await golden("info.json")),
      async (page) => {
        expect(await page.findByText("0.0.1-SNAPSHOT")).toBeDefined();
        const home = page.getByRole("link", { name: "Home" });
        expect(home.getAttribute("aria-current")).toBe("page");
      },
    ],
  ])("%s", async (_, getInfo, check) => {
    // Arrange
    const client = clientWith(getInfo);
    // Act
    render(<App client={client} />);
    // Assert
    await check(screen);
  });
});
