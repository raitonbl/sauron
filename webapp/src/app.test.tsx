import { afterEach, beforeEach, describe, expect, test } from "bun:test";
import { join } from "node:path";
import { cleanup, render, screen, within } from "@testing-library/react";
import type { ApiClient } from "./api/client";
import { decodeInfo, decodeProject } from "./api/decoders";
import type { Info } from "./api/types";
import { App } from "./app";

const GOLDEN = join(import.meta.dir, "../../cli/internal/console/server/rest/testdata/golden");

const golden = (name: string): Promise<unknown> => Bun.file(join(GOLDEN, name)).json();

function clientWith(getInfo: () => Promise<Info>): ApiClient {
  // getInfo is read before a page renders; Home's list never answers here.
  return {
    getInfo,
    listExecutions: () => new Promise(() => {}),
    listProjects: () => new Promise(() => {}),
    listConfiguration: () => new Promise(() => {}),
    getProject: async () => decodeProject(await golden("project.json")),
    fetchProject: () => new Promise(() => {}),
  } as unknown as ApiClient;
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
        expect(await page.findByText("1.0.0-SNAPSHOT")).toBeDefined();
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

describe("TestAppRoutes", () => {
  test.each<[string, string, string]>([
    ["/project/ci/run: the new execution page", "/project/ci/run", "New execution"],
    ["/project/ci: the project's page", "/project/ci", "ci"],
    ["/project/ci/settings: the project's page", "/project/ci/settings", "ci"],
    ["/add-project: the page that adds one", "/add-project", "Add a Git project"],
  ])("%s", async (_, path, heading) => {
    // Arrange
    window.history.replaceState(null, "", path);
    const client = clientWith(async () => decodeInfo(await golden("info.json")));

    // Act
    render(<App client={client} />);

    // Assert
    expect(await screen.findByRole("heading", { level: 1, name: heading })).toBeDefined();
    const sections = within(screen.getByRole("navigation", { name: "Sections" }));
    expect(sections.getByRole("link", { name: "Home" }).getAttribute("aria-current")).toBe("true");
  });
});
