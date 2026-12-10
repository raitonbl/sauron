import { afterEach, describe, expect, test } from "bun:test";
import { join } from "node:path";
import { cleanup, render } from "@testing-library/react";
import { ApiError } from "../api/client";
import { decodeApiErrorBody } from "../api/decoders";
import type { Live } from "../api/stream";
import { ConnectionBanner } from "./connection-banner";

const GOLDEN = join(import.meta.dir, "../../../cli/internal/console/server/rest/testdata/golden");

async function apiError(status: number, code: string): Promise<ApiError> {
  const body: unknown = await Bun.file(join(GOLDEN, "error", `${code}.json`)).json();
  return new ApiError(status, decodeApiErrorBody(body));
}

afterEach(cleanup);

describe("TestConnectionBanner", () => {
  test.each<[string, () => Promise<Live<unknown>>, string, string | undefined, string | undefined]>(
    [
      ["loading", async () => ({ status: "loading" }), "", undefined, undefined],
      ["live", async () => ({ status: "live", state: {} }), "", undefined, undefined],
      [
        "disconnected",
        async () => ({ status: "disconnected", state: {} }),
        "Connection to Sauron lost. Showing the last known state; retrying.",
        undefined,
        undefined,
      ],
      [
        "failed with no state",
        async () => ({ status: "failed", error: await apiError(500, "INTERNAL") }),
        "Sauron is not answering; retrying.",
        undefined,
        undefined,
      ],
      [
        "failed with NOT_FOUND",
        async () => ({ status: "failed", error: await apiError(404, "NOT_FOUND") }),
        "This execution no longer exists.",
        "/",
        undefined,
      ],
      [
        "failed with NOT_FOUND on a scenario page",
        async () => ({ status: "failed", error: await apiError(404, "NOT_FOUND") }),
        "This scenario or its execution no longer exists.",
        "/",
        "This scenario or its execution no longer exists.",
      ],
    ],
  )("%s", async (_, make, text, href, missing) => {
    // Arrange
    const live = await make();
    // Act
    const { container } = render(<ConnectionBanner live={live} missing={missing} />);
    // Assert
    if (text === "") {
      expect(container.innerHTML).toBe("");
      return;
    }
    const banner = container.querySelector('[role="status"]');
    expect(banner?.textContent).toContain(text);
    expect(banner?.querySelector("a")?.getAttribute("href") ?? undefined).toBe(href);
    // Only a state that is being retried spins.
    expect(banner?.querySelector(".spinner") === null).toBe(href !== undefined);
  });
});
