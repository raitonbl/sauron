import { afterEach, describe, expect, test } from "bun:test";
import { join } from "node:path";
import { cleanup, render } from "@testing-library/react";
import { ApiError } from "../api/client";
import { decodeApiErrorBody } from "../api/decoders";
import type { Live } from "../api/stream";
import { ConnectionBanner } from "./connection-banner";

const GOLDEN = join(import.meta.dir, "../../../cli/internal/server/rest/testdata/golden");

async function apiError(status: number, code: string): Promise<ApiError> {
  const body: unknown = await Bun.file(join(GOLDEN, "error", `${code}.json`)).json();
  return new ApiError(status, decodeApiErrorBody(body));
}

afterEach(cleanup);

describe("TestConnectionBanner", () => {
  test.each<[string, () => Promise<Live<unknown>>, string, string | undefined]>([
    ["loading", async () => ({ status: "loading" }), "", undefined],
    ["live", async () => ({ status: "live", state: {} }), "", undefined],
    [
      "disconnected",
      async () => ({ status: "disconnected", state: {} }),
      "Connection to Sauron lost",
      undefined,
    ],
    [
      "failed with NOT_FOUND",
      async () => ({ status: "failed", error: await apiError(404, "NOT_FOUND") }),
      "no longer exists",
      "/",
    ],
    [
      "failed with UNAUTHENTICATED",
      async () => ({ status: "failed", error: await apiError(401, "UNAUTHENTICATED") }),
      "This session has ended",
      undefined,
    ],
  ])("%s", async (_, make, text, href) => {
    // Arrange
    const live = await make();
    // Act
    const { container } = render(<ConnectionBanner live={live} />);
    // Assert
    if (text === "") {
      expect(container.innerHTML).toBe("");
      return;
    }
    const banner = container.querySelector('[role="status"]');
    expect(banner?.textContent).toContain(text);
    expect(banner?.querySelector("a")?.getAttribute("href") ?? undefined).toBe(href);
  });
});
