import { afterEach, describe, expect, jest, test } from "bun:test";
import { join } from "node:path";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { ApiError } from "../api/client";
import { arr } from "../api/decode";
import { decodeApiErrorBody, decodeExecution } from "../api/decoders";
import type { Execution } from "../api/types";
import { StopDialog } from "./stop-dialog";

const GOLDEN = join(import.meta.dir, "../../../cli/internal/console/web/rest/testdata/golden");

async function releaseCheck(): Promise<Execution> {
  const [first] = arr(decodeExecution)(await Bun.file(join(GOLDEN, "execution-list.json")).json());
  if (first === undefined) {
    throw new Error("execution-list.json is empty");
  }
  return first;
}

async function apiError(status: number, code: string): Promise<ApiError> {
  const body: unknown = await Bun.file(join(GOLDEN, "error", `${code}.json`)).json();
  return new ApiError(status, decodeApiErrorBody(body));
}

function confirmInput(): HTMLInputElement {
  return screen.getByLabelText("Type Release check to confirm");
}

function stopButton(): HTMLButtonElement {
  return screen.getByRole("button", { name: "Stop", hidden: true });
}

afterEach(cleanup);

describe("TestStopDialog", () => {
  test.each<[string, string, boolean]>([
    ["nothing typed: disabled", "", true],
    ["wrong case: disabled", "release check", true],
    ["exact name: enabled", "Release check", false],
  ])("%s", async (_, typed, disabled) => {
    // Arrange
    render(
      <StopDialog execution={await releaseCheck()} onClose={() => {}} onStop={async () => {}} />,
    );
    // Act
    fireEvent.change(confirmInput(), { target: { value: typed } });
    // Assert
    expect(stopButton().disabled).toBe(disabled);
  });

  test.each<[string]>([["the text says cancel, never drain"]])("%s", async () => {
    // Arrange
    const execution = await releaseCheck();
    // Act
    render(<StopDialog execution={execution} onClose={() => {}} onStop={async () => {}} />);
    // Assert
    const text = document.querySelector("dialog")?.textContent ?? "";
    expect(text).toContain("Stop Release check?");
    expect(text).toContain(
      "Stopping cancels the execution. In the 3 running scenarios the current step fails and its cleanup runs, and the 8 pending ones are skipped.",
    );
    expect(text).toContain("The button unlocks when the name matches.");
    expect(text).not.toMatch(/drain/i);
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
    fireEvent.change(confirmInput(), { target: { value: "Release check" } });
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
