import { afterEach, describe, expect, jest, mock, test } from "bun:test";
import { act, cleanup, render, screen } from "@testing-library/react";
import { golden } from "../../tests/live";
import { arr } from "../api/decode";
import { decodeExecution } from "../api/decoders";
import type { Execution } from "../api/types";
import { ReportDialog } from "./report-dialog";

async function execution(name: string): Promise<Execution> {
  const found = arr(decodeExecution)(await golden("execution-list.json")).find(
    (e) => e.name === name,
  );
  if (found === undefined) {
    throw new Error(`execution-list.json has no ${name}`);
  }
  return found;
}

const originalClipboard = Object.getOwnPropertyDescriptor(navigator, "clipboard");

afterEach(() => {
  cleanup();
  if (originalClipboard !== undefined) {
    Object.defineProperty(navigator, "clipboard", originalClipboard);
  }
});

describe("TestReportDialog", () => {
  test.each<[string, string, string, string, string]>([
    [
      "RUNNING: still being written",
      "Release check",
      "/home/dev/cli/features",
      "/home/dev/cli/reports/release-check",
      "RUNNINGThe report is still being written.",
    ],
    [
      "COMPLETE: complete",
      "Release 0.0.8",
      "/home/dev/cli/features",
      "/home/dev/cli/reports/release-0.0.8",
      "COMPLETEThe report is complete.",
    ],
  ])("%s", async (_, name, collection, report, status) => {
    // Arrange
    const subject = await execution(name);
    // Act
    render(<ReportDialog execution={subject} onClose={() => {}} />);
    // Assert
    expect(screen.getByRole("dialog", { name: "Access the Report", hidden: true })).toBeDefined();
    expect(screen.getByLabelText<HTMLInputElement>("Collection").value).toBe(collection);
    expect(screen.getByLabelText<HTMLInputElement>("Report").value).toBe(report);
    expect(screen.getByLabelText<HTMLInputElement>("Report").readOnly).toBe(true);
    expect(screen.getByRole("status", { hidden: true }).textContent).toBe(status);
  });

  test.each<[string, string, string, boolean, string]>([
    [
      "Copy the collection path",
      "Copy the collection path",
      "/home/dev/cli/features",
      false,
      "Collection path copied.",
    ],
    [
      "Copy the report path",
      "Copy the report path",
      "/home/dev/cli/reports/release-check",
      false,
      "Report path copied.",
    ],
    [
      "the clipboard refuses",
      "Copy the collection path",
      "/home/dev/cli/features",
      true,
      "Could not copy the collection path.",
    ],
  ])("%s", async (_, button, written, refused, announced) => {
    // Arrange
    const writeText = mock(async (_: string) => {
      if (refused) {
        throw new Error("denied");
      }
    });
    Object.defineProperty(navigator, "clipboard", { value: { writeText }, configurable: true });
    render(<ReportDialog execution={await execution("Release check")} onClose={() => {}} />);
    // Act
    await act(async () => {
      screen.getByRole("button", { name: button, hidden: true }).click();
    });
    // Assert
    expect(writeText).toHaveBeenCalledWith(written);
    expect(document.querySelector('[aria-live="polite"]')?.textContent).toBe(announced);
  });

  test.each<[string]>([["Close closes"]])("%s", async () => {
    // Arrange
    const onClose = jest.fn();
    render(<ReportDialog execution={await execution("Release check")} onClose={onClose} />);
    // Act
    act(() => screen.getByRole("button", { name: "Close", hidden: true }).click());
    // Assert
    expect(onClose).toHaveBeenCalledTimes(1);
  });
});
