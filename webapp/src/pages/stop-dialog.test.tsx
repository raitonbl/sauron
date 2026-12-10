import { afterEach, describe, expect, jest, test } from "bun:test";
import { join } from "node:path";
import { act, cleanup, render, screen } from "@testing-library/react";
import { ApiError } from "../api/client";
import { decodeApiErrorBody, decodeExecution } from "../api/decoders";
import type { Execution } from "../api/types";
import { StopDialog } from "./stop-dialog";

const GOLDEN = join(import.meta.dir, "../../../cli/internal/console/server/rest/testdata/golden");

async function releaseCheck(): Promise<Execution> {
  return decodeExecution(await Bun.file(join(GOLDEN, "execution.json")).json());
}

async function apiError(status: number, code: string): Promise<ApiError> {
  const body: unknown = await Bun.file(join(GOLDEN, "error", `${code}.json`)).json();
  return new ApiError(status, decodeApiErrorBody(body));
}

function stopButton(): HTMLButtonElement {
  return screen.getByRole("button", { name: "Stop", hidden: true });
}

afterEach(cleanup);

describe("TestStopDialog", () => {
  test.each<[string]>([["one click: Stop is ready, nothing to type"]])("%s", async () => {
    // Arrange
    // Act
    render(
      <StopDialog execution={await releaseCheck()} onClose={() => {}} onStop={async () => {}} />,
    );
    // Assert
    expect(stopButton().disabled).toBe(false);
    expect(document.querySelector("dialog input")).toBeNull();
  });

  test.each<[string, Partial<Execution["scenarioCount"]>, string[]]>([
    [
      "the three consequences, never drain",
      {},
      [
        "In the 3 running scenarios, the current step fails and its cleanup runs.",
        "The 8 pending scenarios are skipped.",
        "The 16 scenarios that already finished keep their results.",
      ],
    ],
    [
      "one of each",
      { RUNNING: 1, PENDING: 1, PASSED: 1, FAILED: 0, ERRORED: 0, SKIPPED: 0, CANCELLED: 0 },
      [
        "In the 1 running scenario, the current step fails and its cleanup runs.",
        "The 1 pending scenario is skipped.",
        "The 1 scenario that already finished keeps its result.",
      ],
    ],
  ])("%s", async (_, count, lines) => {
    // Arrange
    const golden = await releaseCheck();
    const execution = { ...golden, scenarioCount: { ...golden.scenarioCount, ...count } };
    // Act
    render(<StopDialog execution={execution} onClose={() => {}} onStop={async () => {}} />);
    // Assert
    const dialog = document.querySelector("dialog");
    expect(dialog?.textContent).toContain("Stop Release check?");
    expect([...(dialog?.querySelectorAll("li") ?? [])].map((li) => li.textContent)).toEqual(lines);
    expect(dialog?.textContent).not.toMatch(/drain/i);
    expect(screen.getByRole("button", { name: "Keep running", hidden: true })).toBeDefined();
  });

  test.each<[string, (() => Promise<ApiError>) | undefined, number, string | undefined]>([
    ["stop answers: closes", undefined, 1, undefined],
    ["ALREADY_FINISHED: closes silently", () => apiError(409, "ALREADY_FINISHED"), 1, undefined],
    [
      "INTERNAL: reason shown, dialog open",
      () => apiError(500, "INTERNAL"),
      0,
      "an internal error occurred",
    ],
  ])("%s", async (_, failure, closes, reason) => {
    // Arrange
    const error = failure === undefined ? undefined : await failure();
    const onStop = jest.fn(async (): Promise<void> => {
      if (error !== undefined) {
        throw error;
      }
    });
    const onClose = jest.fn(() => {});
    render(<StopDialog execution={await releaseCheck()} onClose={onClose} onStop={onStop} />);
    // Act
    await act(async () => {
      stopButton().click();
    });
    // Assert
    expect(onStop).toHaveBeenCalledTimes(1);
    expect(onClose).toHaveBeenCalledTimes(closes);
    if (reason !== undefined) {
      expect(screen.getByRole("alert", { hidden: true }).textContent).toContain(reason);
    }
  });
});
